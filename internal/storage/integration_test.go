package storage_test

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/contacts"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/storage"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/migrations"
)

// requireDocker skips the test when the docker binary is absent, so the suite
// still passes on a machine without Docker while running fully in CI.
func requireDocker(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not installed; skipping testcontainers integration test")
	}
}

// TestContactsRoundTrip runs the real migrations and store against a real
// Postgres in a container, exercising the exact path a deployment uses.
func TestContactsRoundTrip(t *testing.T) {
	requireDocker(t)
	ctx := context.Background()

	pg, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("devops"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("starting postgres container: %v", err)
	}
	t.Cleanup(func() {
		termCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := pg.Terminate(termCtx); err != nil {
			t.Logf("terminating postgres container: %v", err)
		}
	})

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("building connection string: %v", err)
	}

	pool, err := storage.NewPostgres(ctx, dsn)
	if err != nil {
		t.Fatalf("connecting to postgres: %v", err)
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("running migrations: %v", err)
	}

	store := contacts.NewStore(pool)

	created, err := store.Create(ctx, "Fatima")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("Create returned a zero id")
	}
	if created.Name != "Fatima" {
		t.Fatalf("Create name = %q, want %q", created.Name, "Fatima")
	}
	if created.Greeting != nil {
		t.Fatalf("Create greeting = %v, want nil", *created.Greeting)
	}

	got, err := store.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Fatima" {
		t.Fatalf("Get name = %q, want %q", got.Name, "Fatima")
	}

	if err := store.SetGreeting(ctx, created.ID, "Hey Fatima!"); err != nil {
		t.Fatalf("SetGreeting: %v", err)
	}
	got, err = store.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get after SetGreeting: %v", err)
	}
	if got.Greeting == nil || *got.Greeting != "Hey Fatima!" {
		t.Fatalf("Greeting = %v, want %q", got.Greeting, "Hey Fatima!")
	}

	all, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("List length = %d, want 1", len(all))
	}

	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(ctx, created.ID); err != contacts.ErrNotFound {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
}
