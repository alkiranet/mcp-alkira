Alkira MCP Server
---

A [Model Context Protocol](https://modelcontextprotocol.io) (MCP)
server for Alkira.

This server provides access to Alkira system by your choice of your AI
agent and LLMs. It's based on the open source MCP framework
[mcp-go](https://github.com/mark3labs/mcp-go).


HOW TO USE
---

The MCP server needs a tenant Portal URL and API KEY to operate. Fore
each, you could configure one MCP server for it.

The API Key for user could be generated from the portal by following
`Settings` -> `User Management`. There should be a KEY button on each
user.

The detailed configuration for some common tools are listed below:

> [!NOTE]
> In this early stage, all AI agent and tools are changing quickly,
> please refer to each one's documentation for the up-to-date
> instruction on how to configure MCP server.

### Claude Desktop

```json
{
  "mcpServers": {
    "mcp-alkira-test": {
      "command": "mcp-alkira",
      "args": [
        "--portal",
        "YOUR PORTAL URL",
        "--key",
        "YOUR KEY"
      ],
      "env": {}
    }
  }
}
```

### Claude Code

This is CLI, so the configuration is all done through configuration
JSON files. Currently, the CLI is still in its early stage, there are
lots of bugs or inconsistent behaviors.

There are multiple ways to integrate MCP server:

* Using command:

```
$ claude mcp add mcp-alkira <path_to_mcp-alkira-bin>
```

which still needs manual tweak of JSON files after the block is added
to `~/.claude.json`.

* Directly editing configuration file, you will need to add this block
  to `mcpServers` block in `~/.claude.json`:

```json
{
	"command": "PATH-TO-YOUR-MCP-REPO/bin/mcp-alkira",
    "args": [
      "--portal",
      "YOUR PORTAL URL",
      "--key",
      "YOUR API KEY"
    ],
	"env": {}
}
```

E.g. my configuration block on my Mac is like this:

```json
"mcpServers": {
  "mcp-alkira": {
    "command": "/Users/test/mcp/mcp-alkira",
    "args": [
      "--portal",
      "YOUR PORTAL URL",
      "--key",
      "OUR API KEY"
    ],
    "env": {}
},
```

Once you launch `claude`, check MCP status to make sure that it's up:

```bash
╰─$ claude

│ Manage MCP servers                                         │
│                                                            │
│ ❯ 1. mcp-alkira  ✔ connected · Enter to view details       │
│   2. mcp-k8s     ✔ connected · Enter to view details       │
╰────────────────────────────────────────────────────────────╯
   Esc to exit

```

That's it.

## WRITE TOOLS

By default the server serves read tools only. Start it with
`-allowWrite` (or set `AK_MCP_ALLOW_WRITE=true`) to also serve the
create, update and delete tools. Write tools need `-mode stdio`.

A change takes effect in one of three ways; each tool description says
which one applies:

* **Staged** (most connectors, services, policies, lists, segments and
  groups): the change is saved as pending. It reaches the network only
  when it is provisioned from the Alkira portal; no tool provisions.
* **Internal** (`credential`, `user_group`, `zta_constraint`,
  `zta_profile`, `ip_reservation`, `health_probe`, `billing_tag`,
  `connector_ipsec_tunnel_profile`, `peering_gateway_cxp_attachment`):
  the change applies at once inside Alkira. There is nothing to
  provision.
* **Live** (`azure_vnm`, `peering_gateway_cxp`, `peering_gateway_aws_tgw`,
  `peering_gateway_aws_tgw_attachment`, `lumen_intelligent_gateway`): a
  create or a delete acts in Azure, AWS or Lumen at once. A
  `lumen_intelligent_gateway_create` places a billable Lumen order; it is
  sent once and never retried. An update of an `azure_vnm`, a
  `peering_gateway_aws_tgw` or a `lumen_intelligent_gateway` also acts at
  once, and an update of a Direct Connect gateway attachment can. An
  update of a `peering_gateway_cxp` or of any other attachment applies at
  once inside Alkira. There is nothing to provision.

Every delete and every live create take two calls, and so do an update
of the subscriptions of an `azure_vnm` and an update of a Direct Connect
gateway `peering_gateway_aws_tgw_attachment`. The first call sends no
change and returns a preview with a `confirmCode` that is valid for about 5
minutes. The second call, with that code, makes the change. The code is
refused when the object or the request changed since the preview.

> [!WARNING]
> Secret values passed to `credential_create` or `credential_update` are
> visible in the conversation transcript and to the model provider,
> although no tool output shows them. Create and replace long-lived
> cloud secrets in the Alkira portal instead.

The write tools add 210 tools to the tool list. Many clients cap or
truncate long tool lists, so serve only the families you need
with `-writeFamilies` (or `AK_MCP_WRITE_FAMILIES`), a comma-separated
list of family names. A family name is the tool name without the
`_create`, `_update` or `_delete` suffix:

```
mcp-alkira -mode stdio -allowWrite -writeFamilies segment,group,connector_aws_vpc --portal "YOUR PORTAL URL" --key "YOUR KEY"
```

An unknown family name stops the server at start. Without the setting
every family is served. Read tools are always served.

**Tool metadata.** A program that embeds this module can call
`registry.ToolMeta` on the `tools/list` result to get, for each tool,
its family and verb, its effect (`staged`, `internal`, `live`, or
`read` for read tools and `tenant_network_validate`), whether the create
is billable, whether the call takes two steps, its secret fields (the
paths into the arguments whose values are secret, `*` standing for any
array index or map key), and for an update or delete the object it
changes: the id argument, the read tool that shows the object and the
REST path of that object. It returns an error, not partial metadata,
when it cannot place a write tool or tell an argument's secrecy.

## BUILD

You will need Golang to build and you could easily build `mcp-alkira` by:

```
$ make build
```

The following targets are also supported:

* `make fmt`        - Do `gofmt`
* `make vendor`     - Shortcut command to do `go mod tidy` and `go mod vendor`
* `make superclean` - Remove all files not part of the repo (including new files)


AVAILABLE TOOLS
---

> [!NOTE]
> The easiest way to get a list of possible tools is simply asking AI
> agent. It should always give you a list of all available tools.

In AI fashion, just ask the agent what's all available tools from
mcp-alkira.

### Tool Categories

The MCP server provides **273 read tools** organized into the following categories:

#### Tenant & Network
| Tool | Description |
|------|-------------|
| `TenantNetworkSummary` | Get tenant network overview |
| `TenantResourceUsages` | Current resource usage |
| `TenantResourceLimits` | Resource limits |

#### Billing & CXPs
| Tool | Description |
|------|-------------|
| `BillingTagGetAll` | List all billing tags |
| `BillingTagGetById` | Get billing tag by ID |
| `BillingTagGetByName` | Get billing tag by name |
| `BillingTagGetTotal` | Get total billing tag count |
| `CxpGetAll` | List all CXPs |

#### Credentials
| Tool | Description |
|------|-------------|
| `CredentialGetAll/ById/ByName` | Credential metadata; secret values are never returned |

#### Segments & Groups
| Tool | Description |
|------|-------------|
| `SegmentGetAll` | List all segments |
| `SegmentGetById` | Get segment by ID |
| `SegmentGetByName` | Get segment by name |
| `GroupGetById` | Get group by ID |
| `GroupGetByName` | Get group by name |
| `GroupGetTotal` | Get total group count |
| `SegmentResourceGetAll/ById/ByName/Total` | Segment resource operations |
| `SegmentResourceShareGetAll/ById/ByName/Total` | Resource share operations |

#### Connectors

Each connector type supports: `GetAll`, `GetById`, `GetByName`, `GetTotal`
(Azure vHub and Azure VNet third-party have no `GetTotal`)

| Category | Connector Types |
|----------|-----------------|
| **Cloud** | AWS VPC, Azure VNet, Azure vHub, Azure VNet third-party, GCP VPC, OCI VCN |
| **WAN** | AWS Direct Connect, Azure ExpressRoute, GCP Interconnect |
| **SD-WAN** | Cisco, Fortinet, Aruba Edge, Versa, VMware (VeloCloud), Juniper, Meraki, Prisma |
| **Branch** | IPSec, IPSec Advanced, Remote Access |
| **Transit** | AWS TGW |
| **Other** | Internet, Akamai Prolexic, Lumen Intelligent Gateway |

#### Services

Each service type supports: `GetAll`, `GetById`, `GetByName`, `GetTotal`
(BlueCat and F5 vServer Endpoint have no `GetTotal`)

| Service | Description |
|---------|-------------|
| PAN | Palo Alto Networks firewall |
| Fortinet | FortiGate firewall |
| Check Point | Check Point firewall |
| Cisco FTDv | Cisco Firepower Threat Defense |
| Zscaler | Zscaler Internet Access |
| F5 LB | F5 Load Balancer |
| Infoblox | DNS/DHCP/IPAM |
| BlueCat | DNS/DHCP/IPAM |
| F5 vServer Endpoint | F5 load balancer endpoints |

#### Peering Gateways
| Tool | Description |
|------|-------------|
| `PeeringGatewayAwsTgwGetAll/ById` | AWS TGW peering gateways |
| `PeeringGatewayAwsTgwAttachmentGetAll/ById` | AWS TGW peering attachments |
| `PeeringGatewayCxpGetAll/ById/ByName` | CXP peering gateways |
| `PeeringGatewayCxpAttachmentGetAll/ById/ByName` | CXP peering gateway attachments |
| `LumenIntelligentGatewayGetAll/ById/ByName/Total` | Lumen Intelligent Gateways |
| `LumenIntelligentGatewayOnRampRegions` | Lumen on-ramp regions of a CXP |
| `LumenIntelligentGatewayLoopbackSubnets` | Loopback subnets for Lumen connectors |

#### Access & Network Management
| Tool | Description |
|------|-------------|
| `UserGroupGetAll/ById/ByName` | User groups |
| `ZtaProfileGetAll/ById` | Zero trust access profiles |
| `ZtaConstraintGetAll/ById/ByName` | Zero trust access constraints |
| `IpReservationGetAll/ById` | IP reservations |
| `GroupDirectInterConnectorGetAll/ById/ByName` | Direct inter-connector communication groups |
| `FlowCollectorGetAll/ById/ByName` | Flow collectors |
| `HealthProbeGetAll/ById` | Health probes |
| `AzureVnmGetAll/ById/ByName` | Azure virtual network managers |

#### Routes
| Tool | Description |
|------|-------------|
| `GetRoutes` | Query routes with filters |
| `GetRouteCount` | Count routes matching criteria |
| `GetRouteSummary` | Route summary by segment |
| `GetAllRoutes` | Get all routes (use with caution) |

#### Policies

**NAT Policies:**
- `PolicyNatGetAll/ById/ByName/Total` - NAT policy operations
- `PolicyNatRuleGetAll/ById/ByName/Total` - NAT rule operations

**Route Policies:**
- `PolicyRouteGetAll/ById/ByName/Total` - Route policy operations
- `PolicyInterCxpRouteGetAll/ById/ByName` - Inter-CXP route policy operations

**Traffic Policies:**
- `PolicyTrafficGetAll/ById/ByName` - Traffic policy operations
- `PolicyTrafficRuleGetAll/ById/ByName` - Traffic rule operations
- `PolicyTrafficRuleListGetAll/ById/ByName` - Traffic rule list operations

#### Lists
| List Type | Tools |
|-----------|-------|
| AS Path | `ListAsPathGetAll/ById/ByName/Total` |
| BGP Community | `ListCommunityGetAll/ById/ByName/Total` |
| Extended Community | `ListExtendedCommunityGetAll/ById/ByName/Total` |
| DNS Server | `ListDnsServerGetAll/ById/ByName/Total` |
| Global CIDR | `ListGlobalCidrGetAll/ById/ByName/Total` |
| UDR | `ListUdrGetAll/ById/ByName/Total` |
| Prefix | `ListPrefixGetById/ByName/ByPrefix` |
| Policy FQDN | `ListPolicyFqdnGetAll/ById/ByName/Total` |

#### Internet Applications
| Tool | Description |
|------|-------------|
| `InternetApplicationGetAll` | List all internet applications |
| `InternetApplicationGetById` | Get by ID |
| `InternetApplicationGetByName` | Get by name |
| `InternetApplicationGetTotal` | Get total count |

#### Health & Monitoring
| Tool | Description |
|------|-------------|
| `HealthConnectorGetById` | Get connector health status |
| `HealthConnectorInstanceGetById` | Get connector instance health |
| `HealthServiceGetById` | Get service health status |
| `HealthServiceInstanceGetById` | Get service instance health |
| `Alerts` | Get alerts |
| `AuditLogs` | Get audit logs |
| `Jobs` | Get jobs |


COMMAND LINE OPTIONS
---

| Option | Default | Description |
|--------|---------|-------------|
| `--portal` | (required) | Alkira Portal URL |
| `--key` | (required) | API key |
| `--mode` | `stdio` | Server mode: `stdio` or `sse` |
| `--port` | `8081` | Port for SSE mode |
| `--maxToken` | `0` | Max token payload size |


PROMPTS
---

| Prompt | Description |
|--------|-------------|
| `summary` | Generate a quick tenant summary |
