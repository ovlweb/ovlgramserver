package main

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"telesrv/internal/store/postgres"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("TELESRV_POSTGRES_DSN"))
	if err != nil {
		panic("cannot open database")
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		panic("database unavailable")
	}
	defer tx.Rollback(ctx)
	n, err := postgres.NewChannelStore(pool).RepairDiscussionEdits(ctx, tx)
	if err != nil {
		panic(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "--apply" {
		if err = tx.Commit(ctx); err != nil {
			panic(err)
		}
		fmt.Println("repaired", n)
	} else {
		fmt.Println("dry run", n)
	}
}
