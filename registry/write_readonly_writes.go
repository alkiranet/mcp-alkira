package registry

import "github.com/alkiranet/mcp-alkira/writes"

func init() {
	writeFamilies = append(writeFamilies,
		family(writes.PeeringGatewayAwsTgw),
		family(writes.PeeringGatewayAwsTgwAttachment),
		family(writes.ZtaProfile),
	)
}
