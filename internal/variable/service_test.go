package variable

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRedactSensitive(t *testing.T) {
	vars := []*Variable{
		{Key: "plain", Value: "plain"},
		{Key: "sensitive", Value: "secret", Sensitive: true},
	}
	assert.Equal(t, []*Variable{
		{Key: "plain", Value: "plain"},
		{Key: "sensitive", Value: "", Sensitive: true},
	}, redactSensitive(vars))
	// check original is unaltered
	assert.Equal(t, "secret", vars[1].Value)
}
