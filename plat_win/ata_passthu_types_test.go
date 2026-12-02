package plat_win

import (
	"github.com/jc-lab/go-dparm/ata"
	"github.com/jc-lab/go-dparm/test"
	"github.com/stretchr/testify/assert"
	"testing"
)

func Test_ATA_PASSTHROUGH12_Size(t *testing.T) {
	assert.Equal(t, 12, test.SizeOf(t, &ATA_PASSTHROUGH12{}))
}

func Test_ATA_PASSTHROUGH16_Size(t *testing.T) {
	assert.Equal(t, 16, test.SizeOf(t, &ATA_PASSTHROUGH16{}))
}

func Test_ATA_PASSTHROUGH_BitSetters(t *testing.T) {
	c12 := &ATA_PASSTHROUGH12{}
	c12.SetProtocol(PIO_DATA_IN)
	c12.SetMultipleCount(3)
	assert.Equal(t, uint8(PIO_DATA_IN), c12.GetProtocol())
	assert.Equal(t, uint8(3), c12.GetMultipleCount())
	assert.Equal(t, byte(0x68), c12.B01)
	assert.Equal(t, byte(0x00), c12.B02)

	c16 := &ATA_PASSTHROUGH16{}
	c16.SetExtend(true)
	c16.SetProtocol(DMA)
	assert.True(t, c16.IsExtend())
	assert.Equal(t, uint8(DMA), c16.GetProtocol())
	assert.Equal(t, byte(0x0d), c16.B01)
	assert.Equal(t, byte(0x00), c16.B02)
}

func Test_buildAtaPassThroughCdb(t *testing.T) {
	identify := &ata.Tf{Command: ATA_IDENTIFY_DEVICE}
	identify.Lob.Nsect = 1

	tests := []struct {
		name    string
		tf      *ata.Tf
		rw, dma bool
		hasData bool
		want    []byte
	}{
		{
			// The CDB captured from the frozen PC was A1 00 00 ... EC (PROTOCOL 0 = hardware reset).
			name: "identify device", tf: identify, hasData: true,
			want: []byte{0xa1, 0x08, 0x0e, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0xec, 0x00, 0x00},
		},
		{
			name: "pio data out", tf: &ata.Tf{Command: ata.ATA_OP_TRUSTED_SEND, Lob: ata.LbaRegs{Feat: 1, Nsect: 1, Lbam: 0x34, Lbah: 0x12}},
			rw: true, hasData: true,
			want: []byte{0xa1, 0x0a, 0x06, 0x01, 0x01, 0x00, 0x34, 0x12, 0x00, uint8(ata.ATA_OP_TRUSTED_SEND), 0x00, 0x00},
		},
		{
			name: "dma data in", tf: &ata.Tf{Command: ata.ATA_OP_TRUSTED_RECV_DMA, Lob: ata.LbaRegs{Nsect: 2}},
			dma: true, hasData: true,
			want: []byte{0xa1, 0x0c, 0x0e, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, uint8(ata.ATA_OP_TRUSTED_RECV_DMA), 0x00, 0x00},
		},
		{
			name: "non data", tf: &ata.Tf{Command: 0xe7},
			want: []byte{0xa1, 0x06, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xe7, 0x00, 0x00},
		},
		{
			name: "lba48 pio data in",
			tf: &ata.Tf{
				Command: 0x2f, IsLba48: 1, Dev: 0x40,
				Lob: ata.LbaRegs{Feat: 0x11, Nsect: 0x01, Lbal: 0x21, Lbam: 0x31, Lbah: 0x41},
				Hob: ata.LbaRegs{Feat: 0x12, Nsect: 0x02, Lbal: 0x22, Lbam: 0x32, Lbah: 0x42},
			},
			hasData: true,
			want:    []byte{0x85, 0x09, 0x0e, 0x12, 0x11, 0x02, 0x01, 0x22, 0x21, 0x32, 0x31, 0x42, 0x41, 0x40, 0x2f, 0x00},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildAtaPassThroughCdb(tt.tf, tt.rw, tt.dma, tt.hasData)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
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
