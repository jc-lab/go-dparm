package plat_linux

import (
	"fmt"

	"github.com/jc-lab/go-dparm/common"
)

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
