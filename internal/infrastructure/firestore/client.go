package firestore

import (
	"context"
	"fmt"
	"os"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"
)

func NewClient(ctx context.Context, projectID string) (*firestore.Client, error) {
	// 1. Check for Emulator
	if host := os.Getenv("FIRESTORE_EMULATOR_HOST"); host != "" {
		fmt.Printf("Using Firestore Emulator: %s\n", host)
		// Client automatically detects env var
		return firestore.NewClient(ctx, projectID)
	}

	// 2. Check for Credential File
	credFile := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")
	if credFile != "" {
		fmt.Printf("Using Credentials File: %s\n", credFile)
		return firestore.NewClient(ctx, projectID, option.WithCredentialsFile(credFile))
	}

	// 3. Fallback to default auth (e.g. metadata server)
	return firestore.NewClient(ctx, projectID)
}
