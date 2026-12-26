package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/necsus/maki/internal/update"
	"github.com/necsus/maki/internal/version"
)

func runCommand(command string, out io.Writer) error {
	if command == "--version" {
		_, err := fmt.Fprintln(out, version.String())
		return err
	}
	client := update.New()
	if command != "--check" && !version.Stable(client.Current) {
		return errors.New("a development build cannot be replaced")
	}
	if command == "--rollback" {
		if err := client.Rollback(); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Previous version restored. Run maki --version to verify.")
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	release, err := client.Check(ctx, false)
	if err != nil {
		return err
	}
	if !version.Stable(client.Current) {
		_, err = fmt.Fprintln(out, "Development build. Latest stable version:", release.Tag)
		return err
	}
	if !version.Newer(release.Tag, client.Current) {
		_, err = fmt.Fprintln(out, "Maki is up to date:", client.Current)
		return err
	}
	fmt.Fprintf(out, "Maki %s → %s\n%s\n", client.Current, release.Tag, release.URL())
	if command == "--check" {
		return nil
	}
	if err := client.Install(ctx, release.Tag, func(step string) { fmt.Fprintln(out, step) }); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Installed Maki version:", release.Tag)
	return err
}
