package blockchain

import (
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"go.uber.org/zap"
)

// Wallet manages the private key and address for blockchain operations
type Wallet struct {
	privateKey *ecdsa.PrivateKey
	address    common.Address
	logger     *zap.Logger
}

// NewWallet creates a new wallet from the PRIVATE_KEY environment variable
func NewWallet(logger *zap.Logger) (*Wallet, error) {
	privateKeyHex := os.Getenv("PRIVATE_KEY")
	if privateKeyHex == "" {
		return nil, fmt.Errorf("PRIVATE_KEY environment variable not set")
	}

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

	logger.Info("Wallet initialized",
		zap.String("address", address.Hex()),
	)

	return &Wallet{
		privateKey: privateKey,
		address:    address,
		logger:     logger,
	}, nil
}

// GetPrivateKey returns the wallet's private key
func (w *Wallet) GetPrivateKey() *ecdsa.PrivateKey {
	return w.privateKey
}

// GetAddress returns the wallet's Ethereum address
func (w *Wallet) GetAddress() common.Address {
	return w.address
}

// SignHash signs a hash with the wallet's private key
func (w *Wallet) SignHash(hash []byte) ([]byte, error) {
	signature, err := crypto.Sign(hash, w.privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to sign: %w", err)
	}

	// Adjust v value for Ethereum (27/28 instead of 0/1)
	if signature[64] < 27 {
		signature[64] += 27
	}

	return signature, nil
}

// GetChainIDBigInt returns the chain ID as *big.Int
func GetChainIDBigInt(chainID int64) *big.Int {
	return big.NewInt(chainID)
}
