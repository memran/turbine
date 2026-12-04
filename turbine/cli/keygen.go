package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/memran/go-consolekit/console"
)

func RegisterKeyGenCommand(app *console.App) {
	app.Command("key:gen").
		Description("Generate a random 32-byte hex key for jwt_secret").
		Handle(func(ctx *console.Context) error {
			bytes := make([]byte, 32)
			_, err := rand.Read(bytes)
			if err != nil {
				return fmt.Errorf("failed to generate random bytes: %w", err)
			}
			key := hex.EncodeToString(bytes)
			ctx.Line(key)
			ctx.Line("")
			ctx.Line("# Copy the line above into your turbine.yml as session.jwt_secret")
			return nil
		})
}
