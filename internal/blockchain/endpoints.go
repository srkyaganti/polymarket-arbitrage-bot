package blockchain

// PolygonRPCEndpoints are the RPC endpoints for Polygon mainnet
// Ordered by typical latency (fastest first)
var PolygonRPCEndpoints = []string{
	// Tier 1: Premium endpoints (fastest, but require API keys)
	// These will be populated from environment variables in the config
	"${ALCHEMY_RPC_URL}",
	"${QUICKNODE_RPC_URL}",

	// Tier 2: Fast public endpoints with bloXroute BDN
	"https://polygon.rpc.blxrbdn.com",

	// Tier 3: Reliable public endpoints
	"https://polygon-bor-rpc.publicnode.com",
	"https://polygon.llamarpc.com",
	"https://rpc.ankr.com/polygon",

	// Tier 4: Fallback
	"https://polygon-rpc.com",
}

// Contract addresses on Polygon mainnet
const (
	// CTFAddress is the Conditional Token Framework contract
	CTFAddress = "0x4D97DCd97eC945f40cF65F87097ACe5EA0476045"

	// USDCAddress is the USDC.e token on Polygon
	USDCAddress = "0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"

	// ExchangeAddress is the Polymarket Exchange contract
	ExchangeAddress = "0x4bFb41d5B3570DeFd03C39a9A4D8dE6Bd8B8982E"

	// NegRiskAdapterAddress is for multi-outcome markets
	NegRiskAdapterAddress = "0xd91E80cF2E7be2e162c6513ceD06f1dD0dA35296"

	// ChainID for Polygon mainnet
	ChainID = 137
)
