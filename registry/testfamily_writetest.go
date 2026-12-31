//go:build writetest

package registry

import "github.com/alkiranet/mcp-alkira/internal/testfamily"

func init() {
	f := family(testfamily.Family)
	f.noReadTool = true
	writeFamilies = append(writeFamilies, f)
}
