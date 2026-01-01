package auth

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// Polymarket EIP-712 domain for order signing
const (
	// DomainName is the EIP-712 domain name
	DomainName = "Polymarket CTF Exchange"

	// DomainVersion is the EIP-712 domain version
	DomainVersion = "1"

	// ChainID for Polygon mainnet
	ChainIDPolygon = 137

	// Verifying contract address (Polymarket Exchange on Polygon)
	VerifyingContract = "0x4bFb41d5B3570DeFd03C39a9A4D8dE6Bd8B8982E"
)

// OrderData represents the data to be signed for a Polymarket order
type OrderData struct {
	// Order parameters
	Salt       *big.Int       // Random salt for uniqueness
	Maker      common.Address // Address of the order maker
	Signer     common.Address // Address authorized to sign (usually same as maker)
	Taker      common.Address // Address of the taker (0x0 for any)
	TokenID    *big.Int       // Token ID being traded
	MakerAmount *big.Int      // Amount maker provides
	TakerAmount *big.Int      // Amount taker provides
	Expiration  *big.Int      // Expiration timestamp
	Nonce       *big.Int      // Nonce for replay protection
	FeeRateBps  *big.Int      // Fee rate in basis points
	Side        uint8         // 0 = BUY, 1 = SELL
	SignatureType uint8       // Signature type
}

// GetEIP712Domain returns the EIP-712 domain for Polymarket orders
func GetEIP712Domain() apitypes.TypedDataDomain {
	chainID := math.NewHexOrDecimal256(ChainIDPolygon)

	return apitypes.TypedDataDomain{
		Name:              DomainName,
		Version:           DomainVersion,
		ChainId:           chainID,
		VerifyingContract: VerifyingContract,
	}
}

// GetEIP712Types returns the EIP-712 type definitions for Polymarket orders
func GetEIP712Types() apitypes.Types {
	return apitypes.Types{
		"EIP712Domain": []apitypes.Type{
			{Name: "name", Type: "string"},
			{Name: "version", Type: "string"},
			{Name: "chainId", Type: "uint256"},
			{Name: "verifyingContract", Type: "address"},
		},
		"Order": []apitypes.Type{
			{Name: "salt", Type: "uint256"},
			{Name: "maker", Type: "address"},
			{Name: "signer", Type: "address"},
			{Name: "taker", Type: "address"},
			{Name: "tokenId", Type: "uint256"},
			{Name: "makerAmount", Type: "uint256"},
			{Name: "takerAmount", Type: "uint256"},
			{Name: "expiration", Type: "uint256"},
			{Name: "nonce", Type: "uint256"},
			{Name: "feeRateBps", Type: "uint256"},
			{Name: "side", Type: "uint8"},
			{Name: "signatureType", Type: "uint8"},
		},
	}
}

// ToEIP712Message converts OrderData to EIP-712 message format
func (o *OrderData) ToEIP712Message() apitypes.TypedDataMessage {
	return apitypes.TypedDataMessage{
		"salt":          o.Salt.String(),
		"maker":         o.Maker.Hex(),
		"signer":        o.Signer.Hex(),
		"taker":         o.Taker.Hex(),
		"tokenId":       o.TokenID.String(),
		"makerAmount":   o.MakerAmount.String(),
		"takerAmount":   o.TakerAmount.String(),
		"expiration":    o.Expiration.String(),
		"nonce":         o.Nonce.String(),
		"feeRateBps":    o.FeeRateBps.String(),
		"side":          o.Side,
		"signatureType": o.SignatureType,
	}
}

// GetTypedData returns the complete EIP-712 typed data structure
func (o *OrderData) GetTypedData() apitypes.TypedData {
	return apitypes.TypedData{
		Types:       GetEIP712Types(),
		PrimaryType: "Order",
		Domain:      GetEIP712Domain(),
		Message:     o.ToEIP712Message(),
	}
}
