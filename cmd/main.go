package main

import (
	"context"

	"github.com/samber/do/v2"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/boot"
)

func main() {
	i := do.New()
	ctx := context.Background()

	boot.Boot(ctx, i)
}
