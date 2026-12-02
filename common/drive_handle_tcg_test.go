package common

import (
	"testing"

	"github.com/jc-lab/go-dparm/ata"
	"github.com/jc-lab/go-dparm/nvme"
	"github.com/stretchr/testify/assert"
)

// recordingDriver fails the test if a security command reaches the drive.
type recordingDriver struct {
	DriverHandle
	securityCalls int
}

func (d *recordingDriver) SecurityCommand(rw bool, dma bool, protocol uint8, comId uint16, buffer []byte, timeoutSecs int) error {
	d.securityCalls++
	return nil
}

func TestIdentityTrustedComputing_IsSupported(t *testing.T) {
	assert.False(t, ata.IdentityTrustedComputing{A: 0x4000}.IsSupported()) // BARUN SSD that froze
	assert.True(t, ata.IdentityTrustedComputing{A: 0x4001}.IsSupported())
	assert.False(t, ata.IdentityTrustedComputing{A: 0x0001}.IsSupported()) // word not valid
	assert.False(t, ata.IdentityTrustedComputing{A: 0xffff}.IsSupported()) // word not valid
}

func TestTcgDiscovery0_SkipsDeviceWithoutSecuritySupport(t *testing.T) {
	ataNoTc := &DriveHandleImpl{Info: DriveInfo{AtaIdentity: &ata.IdentityDeviceData{TrustComputing: ata.IdentityTrustedComputing{A: 0x4000}}}}
	drv := &recordingDriver{}
	ataNoTc.Dh = drv
	assert.ErrorIs(t, ataNoTc.TcgDiscovery0(), ErrNotSupportThisDevice)
	assert.Equal(t, 0, drv.securityCalls)
	assert.Equal(t, 0, ataNoTc.Info.TcgSupport)

	nvmeNoSec := &DriveHandleImpl{Info: DriveInfo{NvmeIdentity: &nvme.IdentifyController{Oacs: 0x0006}}}
	drv = &recordingDriver{}
	nvmeNoSec.Dh = drv
	assert.ErrorIs(t, nvmeNoSec.TcgDiscovery0(), ErrNotSupportThisDevice)
	assert.Equal(t, 0, drv.securityCalls)
}

func TestTcgDiscovery0_SendsWhenSupported(t *testing.T) {
	ataTc := &DriveHandleImpl{Info: DriveInfo{AtaIdentity: &ata.IdentityDeviceData{TrustComputing: ata.IdentityTrustedComputing{A: 0x4001}}}}
	drv := &recordingDriver{}
	ataTc.Dh = drv
	_ = ataTc.TcgDiscovery0()
	assert.Equal(t, 1, drv.securityCalls)
}
