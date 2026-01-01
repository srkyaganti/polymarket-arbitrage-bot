package auth

import (
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"go.uber.org/zap"
)

// Signer handles EIP-712 signing for Polymarket orders
type Signer struct {
	privateKey *ecdsa.PrivateKey
	address    common.Address
	logger     *zap.Logger
	nonce      *big.Int
}

// NewSigner creates a new order signer from a private key
func NewSigner(privateKeyHex string, logger *zap.Logger) (*Signer, error) {
	// Remove 0x prefix if present
	privateKeyHex = strings.TrimPrefix(privateKeyHex, "0x")

	// Parse private key
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}

	// Derive address from private key
	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("error casting public key to ECDSA")
	}

	address := crypto.PubkeyToAddress(*publicKeyECDSA)

	logger.Info("Order signer initialized",
		zap.String("address", address.Hex()),
	)

	return &Signer{
		privateKey: privateKey,
		address:    address,
		logger:     logger,
		nonce:      big.NewInt(0),
	}, nil
}

// GetAddress returns the signer's Ethereum address
func (s *Signer) GetAddress() common.Address {
	return s.address
}

// GetNextNonce returns and increments the nonce
func (s *Signer) GetNextNonce() *big.Int {
	current := new(big.Int).Set(s.nonce)
	s.nonce.Add(s.nonce, big.NewInt(1))
	return current
}

// SignOrder signs an order using EIP-712
func (s *Signer) SignOrder(orderData *OrderData) (string, error) {
	// Get typed data
	typedData := orderData.GetTypedData()

	// Hash the typed data
	domainSeparator, err := typedData.HashStruct("EIP712Domain", typedData.Domain.Map())
	if err != nil {
		return "", fmt.Errorf("failed to hash domain: %w", err)
	}

	typedDataHash, err := typedData.HashStruct(typedData.PrimaryType, typedData.Message)
	if err != nil {
		return "", fmt.Errorf("failed to hash message: %w", err)
	}

	// Construct the final hash: keccak256("\x19\x01" ‖ domainSeparator ‖ typedDataHash)
	rawData := []byte(fmt.Sprintf("\x19\x01%s%s", string(domainSeparator), string(typedDataHash)))
	hash := crypto.Keccak256Hash(rawData)

	// Sign the hash
	signature, err := crypto.Sign(hash.Bytes(), s.privateKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign: %w", err)
	}

	// Adjust v value (Ethereum uses 27/28 instead of 0/1)
	if signature[64] < 27 {
		signature[64] += 27
	}

	// Return as hex string with 0x prefix
	return hexutil.Encode(signature), nil
}

// CreateBuyOrder creates and signs a buy order
func (s *Signer) CreateBuyOrder(
	tokenID string,
	price string,    // Price as decimal string (e.g., "0.55")
	size string,     // Size as decimal string (e.g., "100")
	expiration time.Time,
) (*OrderData, string, error) {
	// Parse token ID
	tokenIDBig, ok := new(big.Int).SetString(tokenID, 10)
	if !ok {
		return nil, "", fmt.Errorf("invalid token ID: %s", tokenID)
	}

	// Parse price and size (assuming they're in human-readable format)
	// For production, you'd need proper decimal handling
	priceBig, ok := new(big.Int).SetString(price, 10)
	if !ok {
		return nil, "", fmt.Errorf("invalid price: %s", price)
	}

	sizeBig, ok := new(big.Int).SetString(size, 10)
	if !ok {
		return nil, "", fmt.Errorf("invalid size: %s", size)
	}

	// Generate random salt for uniqueness
	saltHash := crypto.Keccak256Hash([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
	salt := new(big.Int).SetBytes(saltHash.Bytes())

	orderData := &OrderData{
		Salt:          salt,
		Maker:         s.address,
		Signer:        s.address,
		Taker:         common.HexToAddress("0x0000000000000000000000000000000000000000"), // Any taker
		TokenID:       tokenIDBig,
		MakerAmount:   priceBig,
		TakerAmount:   sizeBig,
		Expiration:    big.NewInt(expiration.Unix()),
		Nonce:         s.GetNextNonce(),
		FeeRateBps:    big.NewInt(0),  // No fees for now
		Side:          0,                // 0 = BUY
		SignatureType: 0,                // EOA signature
	}

	signature, err := s.SignOrder(orderData)
	if err != nil {
		return nil, "", err
	}

	s.logger.Debug("Buy order signed",
		zap.String("token_id", tokenID),
		zap.String("price", price),
		zap.String("size", size),
		zap.String("signature", signature),
	)

	return orderData, signature, nil
}

// CreateSellOrder creates and signs a sell order
func (s *Signer) CreateSellOrder(
	tokenID string,
	price string,
	size string,
	expiration time.Time,
) (*OrderData, string, error) {
	// Parse token ID
	tokenIDBig, ok := new(big.Int).SetString(tokenID, 10)
	if !ok {
		return nil, "", fmt.Errorf("invalid token ID: %s", tokenID)
	}

	// Parse price and size
	priceBig, ok := new(big.Int).SetString(price, 10)
	if !ok {
		return nil, "", fmt.Errorf("invalid price: %s", price)
	}

	sizeBig, ok := new(big.Int).SetString(size, 10)
	if !ok {
		return nil, "", fmt.Errorf("invalid size: %s", size)
	}

	// Generate random salt
	saltHash := crypto.Keccak256Hash([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
	salt := new(big.Int).SetBytes(saltHash.Bytes())

	orderData := &OrderData{
		Salt:          salt,
		Maker:         s.address,
		Signer:        s.address,
		Taker:         common.HexToAddress("0x0000000000000000000000000000000000000000"),
		TokenID:       tokenIDBig,
		MakerAmount:   sizeBig,  // For sell, maker provides the token
		TakerAmount:   priceBig, // Taker provides the payment
		Expiration:    big.NewInt(expiration.Unix()),
		Nonce:         s.GetNextNonce(),
		FeeRateBps:    big.NewInt(0),
		Side:          1,  // 1 = SELL
		SignatureType: 0,
	}

	signature, err := s.SignOrder(orderData)
	if err != nil {
		return nil, "", err
	}

	s.logger.Debug("Sell order signed",
		zap.String("token_id", tokenID),
		zap.String("price", price),
		zap.String("size", size),
		zap.String("signature", signature),
	)

	return orderData, signature, nil
}

// VerifySignature verifies an EIP-712 signature
func VerifySignature(orderData *OrderData, signature string, expectedAddress common.Address) (bool, error) {
	// Remove 0x prefix
	signature = strings.TrimPrefix(signature, "0x")

	// Decode signature
	sigBytes, err := hex.DecodeString(signature)
	if err != nil {
		return false, fmt.Errorf("failed to decode signature: %w", err)
	}

	if len(sigBytes) != 65 {
		return false, fmt.Errorf("invalid signature length: %d", len(sigBytes))
	}

	// Get typed data hash
	typedData := orderData.GetTypedData()
	domainSeparator, err := typedData.HashStruct("EIP712Domain", typedData.Domain.Map())
	if err != nil {
		return false, fmt.Errorf("failed to hash domain: %w", err)
	}

	typedDataHash, err := typedData.HashStruct(typedData.PrimaryType, typedData.Message)
	if err != nil {
		return false, fmt.Errorf("failed to hash message: %w", err)
	}

	rawData := []byte(fmt.Sprintf("\x19\x01%s%s", string(domainSeparator), string(typedDataHash)))
	hash := crypto.Keccak256Hash(rawData)

	// Recover public key from signature
	// Adjust v value back to 0/1
	sigBytes[64] -= 27

	pubKey, err := crypto.SigToPub(hash.Bytes(), sigBytes)
	if err != nil {
		return false, fmt.Errorf("failed to recover public key: %w", err)
	}

	recoveredAddress := crypto.PubkeyToAddress(*pubKey)

	return recoveredAddress == expectedAddress, nil
}
