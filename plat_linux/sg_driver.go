//go:build linux
// +build linux

package plat_linux

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/jc-lab/go-dparm/ata"
	"github.com/jc-lab/go-dparm/common"
	"github.com/jc-lab/go-dparm/internal"
	"github.com/jc-lab/go-dparm/scsi"
	"github.com/lunixbochs/struc"
)

const (
	SG_IO = 0x2285
)

type SgDriver struct {
	LinuxDriver
}

type SgDriverHandle struct {
	common.AtaDriverHandle
	d        *SgDriver
	fd       int
	identity [512]byte
}

func tfToLba(tf *ata.Tf) uint64 {
	var lba24, lbah uint32
	var lba64 uint64

	lba24 = (uint32(tf.Lob.Lbah) << 16) | (uint32(tf.Lob.Lbam) << 8) | (uint32(tf.Lob.Lbal))
	if tf.IsLba48 != 0 {
		lbah = ((uint32(tf.Hob.Lbah) << 16) | (uint32(tf.Hob.Lbam) << 8) | (uint32(tf.Hob.Lbal)))
	} else {
		lbah = uint32(tf.Dev & 0x0f)
	}
	lba64 = (uint64(lbah) << 24) | uint64(lba24)
	return lba64
}

func NewSgDriver() *SgDriver {
	return &SgDriver{}
}

func (d *SgDriver) OpenByFd(fd int) (common.DriverHandle, error) {
	driverHandle, err := d.openImpl(fd)
	if err != nil {
		return nil, err
	}
	return driverHandle, err
}

func (d *SgDriver) openImpl(fd int) (*SgDriverHandle, error) {
	tf := &ata.Tf{
		Command: ATA_IDENTIFY_DEVICE,
	}
	tf.Lob.Nsect = 1

	dataBuffer := internal.NewAlignedBuffer(512, 512)

	if err := d.doTaskFileCmd(fd, false, false, tf, dataBuffer.GetBuffer(), 10); err != nil {
		return nil, err
	}

	driverHandle := &SgDriverHandle{
		d:  d,
		fd: fd,
	}
	dataBuffer.ResetRead()
	dataBuffer.Read(driverHandle.identity[:])

	return driverHandle, nil
}

func (d *SgDriver) doTaskFileCmd(fd int, rw bool, dma bool, tf *ata.Tf, data []byte, timeoutSecs int) error {
	hasData := len(data) > 0

	// Clear the receive buffer only; the buffer of a write is the payload.
	if !rw && hasData {
		for i := range data {
			data[i] = 0
		}
	}

	cmdBuffer, err := buildAtaPassThroughCdb(tf, rw, dma, hasData)
	if err != nil {
		return err
	}

	sgParams := SG_IO_HDR_WITH_SENSE_BUF{}
	sgParams.InterfaceID = 'S'
	// sg_io_hdr.timeout is in milliseconds. Passing seconds here gave a 3 ms
	// timeout, and a timed out ATA command makes libata error handling reset the link.
	sgParams.Timeout = uint32(timeoutSecs) * 1000
	sgParams.MxSbLen = uint8(unsafe.Sizeof(sgParams.SenseData))
	sgParams.Sbp = &sgParams.SenseData[0]
	sgParams.PackID = int32(tfToLba(tf))
	sgParams.CmdLen = byte(len(cmdBuffer))
	sgParams.Cmdp = &cmdBuffer[0]

	var alignedBuffer *internal.AlignedBuffer = nil
	if hasData {
		sgParams.DxferDirection = int32(internal.Ternary(rw, SG_DXFER_TO_DEV, SG_DXFER_FROM_DEV))
		sgParams.DxferLen = uint32(len(data))
		sgParams.Dxferp = uintptr(unsafe.Pointer(&data[0]))
		if !internal.IsAlignedPointer(512, sgParams.Dxferp) {
			alignedBuffer = internal.NewAlignedBuffer(512, len(data))
			if rw {
				alignedBuffer.ResetWrite()
				alignedBuffer.Write(data)
			}
			sgParams.Dxferp = uintptr(unsafe.Pointer(alignedBuffer.GetPointer()))
		}
	} else {
		sgParams.DxferDirection = SG_DXFER_NONE
	}

	// SG_IO takes a user pointer, so there is no buffered fallback like the
	// Windows IOCTL_*_PASS_THROUGH one; a second attempt would only repeat this call.
	rootError := ioctl(fd, SG_IO, uintptr(unsafe.Pointer(&sgParams)))
	if rootError == nil {
		rootError = sgTransportError(&sgParams.SG_IO_HDR)
	}
	if rootError == nil && !rw && alignedBuffer != nil {
		alignedBuffer.ResetRead()
		alignedBuffer.Read(data)
	}
	runtime.KeepAlive(cmdBuffer)
	runtime.KeepAlive(data)

	var senseInfo scsi.SENSE_DATA
	copyToPointer(unsafe.Pointer(&senseInfo), sgParams.SenseData[:], int(unsafe.Sizeof(senseInfo)))

	if rootError == nil {
		// ?? if sgParams.SenseInfo.IsValid() && sgParams.SenseInfo.GetSenseKey() != 0
		if senseInfo.GetSenseKey() != 0 {
			return &common.DparmError{
				DriverStatus: sgParams.Status,
				Message: fmt.Sprintf("SCSI status: %02x, Sense key: %#02x, ASC: %#02x, ASCQ: %#02x",
					sgParams.Status,
					senseInfo.GetSenseKey(), senseInfo.AdditionalSenseCode, senseInfo.AdditionalSenseCodeQualifier),
				SenseData: &senseInfo,
			}
		}
	}

	desc := sgParams.SenseData[8:]

	tf.IsLba48 = desc[2] & 1
	tf.Error = desc[3]
	tf.Lob.Nsect = desc[5]
	tf.Lob.Lbal = desc[7]
	tf.Lob.Lbam = desc[9]
	tf.Lob.Lbah = desc[11]
	tf.Dev = desc[12]
	tf.Status = desc[13]
	tf.Hob.Feat = 0
	if tf.IsLba48 != 0 {
		tf.Hob.Nsect = desc[4]
		tf.Hob.Lbal = desc[6]
		tf.Hob.Lbam = desc[8]
		tf.Hob.Lbah = desc[10]
	} else {
		tf.Hob.Nsect = 0
		tf.Hob.Lbal = 0
		tf.Hob.Lbam = 0
		tf.Hob.Lbah = 0
	}

	return rootError
}

func (s *SgDriverHandle) GetDriverName() string {
	return "LinuxScsiDriver"
}

func (s *SgDriverHandle) GetDrivingType() common.DrivingType {
	return common.DrivingAtapi
}

func (s *SgDriverHandle) ReopenWritable() error {
	return nil
}

func (s *SgDriverHandle) Close() {
	_ = unix.Close(s.fd)
}

func (s *SgDriverHandle) GetIdentity() []byte {
	return s.identity[:]
}

func (s *SgDriverHandle) DoTaskFileCmd(rw bool, dma bool, tf *ata.Tf, data []byte, timeoutSecs int) error {
	return s.d.doTaskFileCmd(s.fd, rw, dma, tf, data, timeoutSecs)
}

func (s *SgDriverHandle) SecurityCommand(rw bool, dma bool, protocol uint8, comId uint16, buffer []byte, timeoutSecs int) error {
	return scsiSecurityCommand(s.fd, rw, dma, protocol, comId, buffer, timeoutSecs)
}

func scsiSecurityCommand(fd int, rw bool, dma bool, protocol uint8, comId uint16, data []byte, timeoutSecs int) error {
	if len(data) == 0 {
		return fmt.Errorf("security command requires a data buffer")
	}

	if !rw {
		for i := range data {
			data[i] = 0
		}
	}

	cdb := &SCSI_SECURITY_PROTOCOL{}
	if rw {
		cdb.OperationCode = SCSIOP_SECURITY_PROTOCOL_OUT
	} else {
		cdb.OperationCode = SCSIOP_SECURITY_PROTOCOL_IN
	}
	cdb.Protocol = protocol
	cdb.ProtocolSp = comId
	cdb.Length = uint32(len(data))

	sizeOfCdb, err := struc.Sizeof(cdb)
	if err != nil {
		return err
	}
	cmdBuffer := make([]byte, sizeOfCdb)
	if err := struc.Pack(internal.NewWrappedBuffer(cmdBuffer), cdb); err != nil {
		return err
	}

	sgParams := SG_IO_HDR_WITH_SENSE_BUF{}
	sgParams.InterfaceID = 'S'
	sgParams.Timeout = uint32(timeoutSecs) * 1000
	sgParams.DxferDirection = int32(internal.Ternary(rw, SG_DXFER_TO_DEV, SG_DXFER_FROM_DEV))
	// mx_sb_len is the input; sb_len_wr is written by the kernel.
	sgParams.MxSbLen = uint8(unsafe.Sizeof(sgParams.SenseData))
	sgParams.Sbp = &sgParams.SenseData[0]
	sgParams.CmdLen = byte(sizeOfCdb)
	sgParams.Cmdp = &cmdBuffer[0]
	sgParams.DxferLen = uint32(len(data))

	var alignedBuffer *internal.AlignedBuffer = nil
	sgParams.Dxferp = uintptr(unsafe.Pointer(&data[0]))
	if !internal.IsAlignedPointer(512, sgParams.Dxferp) {
		alignedBuffer = internal.NewAlignedBuffer(512, len(data))
		if rw {
			alignedBuffer.ResetWrite()
			alignedBuffer.Write(data)
		}
		sgParams.Dxferp = uintptr(unsafe.Pointer(alignedBuffer.GetPointer()))
	}

	rootError := ioctl(fd, SG_IO, uintptr(unsafe.Pointer(&sgParams)))
	if rootError == nil {
		rootError = sgTransportError(&sgParams.SG_IO_HDR)
	}
	if rootError == nil && !rw && alignedBuffer != nil {
		alignedBuffer.ResetRead()
		alignedBuffer.Read(data)
	}
	runtime.KeepAlive(cmdBuffer)
	runtime.KeepAlive(data)

	var senseInfo scsi.SENSE_DATA
	copyToPointer(unsafe.Pointer(&senseInfo), sgParams.SenseData[:], int(unsafe.Sizeof(senseInfo)))

	if rootError == nil {
		// ?? if scsiParams.SenseInfo.IsValid() && scsiParams.SenseInfo.GetSenseKey() != 0
		if senseInfo.GetSenseKey() != 0 {
			return &common.DparmError{
				DriverStatus: sgParams.Status,
				Message: fmt.Sprintf("SCSI Status: %02x, Sense Key: %#02x, ASC: %#02x, ASCQ: %#02x",
					sgParams.Status,
					senseInfo.GetSenseKey(), senseInfo.AdditionalSenseCode, senseInfo.AdditionalSenseCodeQualifier),
				SenseData: &senseInfo,
			}
		}
	}

	return rootError
}

// sgTransportError reports failures that SG_IO returns through the header
// instead of errno, such as a command timeout (host_status DID_TIME_OUT).
func sgTransportError(hdr *SG_IO_HDR) error {
	// The low 3 bits of driver_status hold the driver error; DRIVER_SENSE (0x08)
	// only says that sense data is present and is handled by the caller.
	if hdr.HostStatus != 0 || hdr.DriverStatus&0x07 != 0 {
		return &common.DparmError{
			DriverStatus: hdr.Status,
			Message: fmt.Sprintf("SG_IO failed: host_status=%#x, driver_status=%#x, status=%#x",
				hdr.HostStatus, hdr.DriverStatus, hdr.Status),
		}
	}
	return nil
}
