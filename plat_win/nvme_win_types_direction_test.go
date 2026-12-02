package plat_win

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_nvmeOpcodeDirection(t *testing.T) {
	assert.Equal(t, uint32(NVME_FROM_HOST_TO_DEV), nvmeOpcodeDirection(NVME_ADMIN_OP_SECURITY_SEND))
	assert.Equal(t, uint32(NVME_FROM_DEV_TO_HOST), nvmeOpcodeDirection(NVME_ADMIN_OP_SECURITY_RECV))
	assert.Equal(t, uint32(NVME_FROM_DEV_TO_HOST), nvmeOpcodeDirection(NVME_ADMIN_OP_IDENTIFY))
	assert.Equal(t, uint32(NVME_FROM_DEV_TO_HOST), nvmeOpcodeDirection(NVME_ADMIN_OP_GET_LOG_PAGE))
	assert.Equal(t, uint32(NVME_NO_DATA_TX), nvmeOpcodeDirection(NVME_ADMIN_OP_ABORT_CMD))
}
