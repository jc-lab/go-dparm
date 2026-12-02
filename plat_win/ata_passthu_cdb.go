package plat_win

import (
	"github.com/jc-lab/go-dparm/ata"
	"github.com/jc-lab/go-dparm/internal"
	"github.com/lunixbochs/struc"
)

// ataPassThroughProtocol picks the SAT PROTOCOL field for a task file command.
//
// The field must never be left at zero: PROTOCOL 0 means "ATA hardware reset"
// in SAT, so a CDB built without setting it asks the translation layer
// (storahci, a USB bridge, ...) to reset the device instead of running the
// command. This happened in production with IDENTIFY DEVICE on a system disk
// and froze the whole machine.
func ataPassThroughProtocol(rw bool, dma bool, hasData bool) uint8 {
	switch {
	case !hasData:
		return NON_DATA
	case dma:
		return DMA
	case rw:
		return PIO_DATA_OUT
	default:
		return PIO_DATA_IN
	}
}

// buildAtaPassThroughCdb builds an ATA PASS-THROUGH(12) CDB, or (16) for LBA48
// commands. When the command transfers data, the transfer length is taken from
// the COUNT field in 512 byte blocks (T_LENGTH=2, BYTE_BLOCK=1), so
// tf.Lob.Nsect (and tf.Hob.Nsect for LBA48) must match the buffer size.
func buildAtaPassThroughCdb(tf *ata.Tf, rw bool, dma bool, hasData bool) ([]byte, error) {
	var cdb interface{}

	if tf.IsLba48 != 0 {
		c := &ATA_PASSTHROUGH16{
			OperationCode:   SCSIOP_ATA_PASSTHROUGH16,
			Features7_0:     tf.Lob.Feat,
			Features15_8:    tf.Hob.Feat,
			SectorCount7_0:  tf.Lob.Nsect,
			SectorCount15_8: tf.Hob.Nsect,
			LbaLow7_0:       tf.Lob.Lbal,
			LbaLow15_8:      tf.Hob.Lbal,
			LbaMid7_0:       tf.Lob.Lbam,
			LbaMid15_8:      tf.Hob.Lbam,
			LbaHigh7_0:      tf.Lob.Lbah,
			LbaHigh15_8:     tf.Hob.Lbah,
			Device:          tf.Dev,
			Command:         uint8(tf.Command),
			Control:         0, // always zero
		}
		c.SetExtend(true)
		c.SetProtocol(ataPassThroughProtocol(rw, dma, hasData))
		if hasData {
			c.SetTLength(2) // transfer length in the COUNT field
			c.SetByteBlock(true)
			c.SetTDir(!rw)
		}
		cdb = c
	} else {
		c := &ATA_PASSTHROUGH12{
			OperationCode: SCSIOP_ATA_PASSTHROUGH12,
			Features:      tf.Lob.Feat,
			SectorCount:   tf.Lob.Nsect,
			LbaLow:        tf.Lob.Lbal,
			LbaMid:        tf.Lob.Lbam,
			LbaHigh:       tf.Lob.Lbah,
			Device:        tf.Dev,
			Command:       uint8(tf.Command),
			Control:       0, // always zero
		}
		c.SetProtocol(ataPassThroughProtocol(rw, dma, hasData))
		if hasData {
			c.SetTLength(2) // transfer length in the COUNT field
			c.SetByteBlock(true)
			c.SetTDir(!rw)
		}
		cdb = c
	}

	n, err := struc.Sizeof(cdb)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, n)
	if err := struc.PackWithOptions(internal.NewWrappedBuffer(buf), cdb, internal.GetStrucOptions()); err != nil {
		return nil, err
	}
	return buf, nil
}
