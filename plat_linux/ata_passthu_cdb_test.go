package plat_linux

import (
	"testing"

	"github.com/jc-lab/go-dparm/ata"
	"github.com/stretchr/testify/assert"
)

func Test_buildAtaPassThroughCdb(t *testing.T) {
	identify := &ata.Tf{Command: ATA_IDENTIFY_DEVICE}
	identify.Lob.Nsect = 1

	got, err := buildAtaPassThroughCdb(identify, false, false, true)
	assert.NoError(t, err)
	assert.Equal(t, []byte{0xa1, 0x08, 0x0e, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0xec, 0x00, 0x00}, got)

	// non-data: CK_COND so the ATA registers are returned in the sense data
	got, err = buildAtaPassThroughCdb(&ata.Tf{Command: 0xe7}, false, false, false)
	assert.NoError(t, err)
	assert.Equal(t, []byte{0xa1, 0x06, 0x20, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xe7, 0x00, 0x00}, got)

	lba48 := &ata.Tf{Command: 0x35, IsLba48: 1, Lob: ata.LbaRegs{Nsect: 8}}
	got, err = buildAtaPassThroughCdb(lba48, true, true, true)
	assert.NoError(t, err)
	assert.Equal(t, byte(0x85), got[0])
	assert.Equal(t, byte(SG_ATA_PROTO_DMA<<1|1), got[1])
	assert.Equal(t, byte(0x06), got[2]) // T_DIR=0 (to device), BYTE_BLOCK, T_LENGTH=2
}

func Test_ataPassThroughProtocol_NeverHardReset(t *testing.T) {
	for _, rw := range []bool{false, true} {
		for _, dma := range []bool{false, true} {
			for _, hasData := range []bool{false, true} {
				assert.NotEqual(t, uint8(HARD_RESET), ataPassThroughProtocol(rw, dma, hasData))
			}
		}
	}
}

func Test_sgTransportError(t *testing.T) {
	assert.NoError(t, sgTransportError(&SG_IO_HDR{}))
	assert.NoError(t, sgTransportError(&SG_IO_HDR{DriverStatus: 0x08})) // DRIVER_SENSE only
	assert.Error(t, sgTransportError(&SG_IO_HDR{HostStatus: 0x03}))     // DID_TIME_OUT
	assert.Error(t, sgTransportError(&SG_IO_HDR{DriverStatus: 0x06}))   // DRIVER_TIMEOUT
}
