// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"fmt"
)

// NewConnectorPrismaSdwan returns the read API of Prisma SD-WAN connectors.
func NewConnectorPrismaSdwan(ac *AlkiraClient) *AlkiraApi[ConnectorPrismaSdwanConfig] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/prisma-sdwan-connectors", ac.URI, ac.TenantNetworkId)
	api := &AlkiraApi[ConnectorPrismaSdwanConfig]{ac, uri, PaginationOn}
	return api
}
