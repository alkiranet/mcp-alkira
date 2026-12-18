package handlers

import ak "github.com/alkiranet/client-go/tenant"

// ConnectorReads returns the get_all, get_by_id, get_by_name and get_total
// handlers of a connector family, in the order tools.connectorReadTools
// lists the tools. The bodies are returned as the backend sends them: the
// Juniper, Meraki, Prisma SD-WAN and Akamai Prolexic connectors name their
// credentials by id and carry no secret.
func ConnectorReads[T any](newAPI func(*ak.AlkiraClient) *ak.AlkiraApi[T]) []func(*ak.AlkiraClient) ToolHandler {
	api := func(client *ak.AlkiraClient) reader { return newAPI(client) }
	return []func(*ak.AlkiraClient) ToolHandler{
		cloudGetAll(api),
		cloudGetByID(api, "connectorId"),
		cloudGetByName(api, "connectorName"),
		getTotal(api),
	}
}
