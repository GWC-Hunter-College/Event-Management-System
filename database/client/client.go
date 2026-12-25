// Package client executes the extracted MySQL queries without provider-specific
// credential lookup or application policy. No connection is opened at import time.
package client

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/GWC-Hunter-College/Event-Management-System/database/queries"
)

// Client owns a database connection pool. Close it when its owner shuts down.
type Client struct {
	conn *sqlx.DB
}

// Open creates a lazy MySQL pool from caller-supplied configuration. It does not
// dial or ping a server. Start with mysql.NewConfig() for the driver's defaults;
// the caller supplies credentials, network/address, database name and TLS options.
func Open(config mysql.Config) (*Client, error) {
	connector, err := mysql.NewConnector(&config)
	if err != nil {
		return nil, err
	}
	return &Client{conn: sqlx.NewDb(sql.OpenDB(connector), "mysql")}, nil
}

// Ping explicitly checks connectivity using the caller's context.
func (c *Client) Ping(ctx context.Context) error {
	return c.conn.PingContext(ctx)
}

// LimitPool caps how many connections the pool opens, and closes each one after lifetime,
// before the server or a proxy drops it. Without this, there's no limit to either.
func (c *Client) LimitPool(connections int, lifetime time.Duration) {
	c.conn.SetMaxOpenConns(connections)
	c.conn.SetMaxIdleConns(connections)
	c.conn.SetConnMaxLifetime(lifetime)
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// Query identifies an embedded SQL file relative to database/queries/ and its
// positional arguments. SQL contents and argument ordering are preserved.
type Query struct {
	Filepath string
	Args     []any
}

func NewQuery(filepath string, args ...any) Query {
	return Query{Filepath: filepath, Args: args}
}

// Runner runs queries. A *Client runs each one on its own, and a *Tx runs them all in
// one transaction, so code that takes a Runner works in both.
type Runner interface {
	// Get scans the first row into dest, returning sql.ErrNoRows if none is found.
	Get(ctx context.Context, dest any, query Query) error
	// Select scans all returned rows into the slice pointed to by dest.
	Select(ctx context.Context, dest any, query Query) error
	// Exec executes one statement and returns its affected rows and insert ID.
	Exec(ctx context.Context, query Query) (sql.Result, error)
}

var (
	_ Runner = (*Client)(nil)
	_ Runner = (*Tx)(nil)
)

// Get scans the first row into dest, returning sql.ErrNoRows if none is found.
func (c *Client) Get(ctx context.Context, dest any, query Query) error {
	return get(ctx, c.conn, dest, query)
}

// Select scans all returned rows into the slice pointed to by dest.
func (c *Client) Select(ctx context.Context, dest any, query Query) error {
	return choose(ctx, c.conn, dest, query)
}

// Exec executes one statement and returns its affected rows and insert ID.
func (c *Client) Exec(ctx context.Context, query Query) (sql.Result, error) {
	return exec(ctx, c.conn, query)
}

// Tx runs queries inside the transaction that WithTx opened. It's only valid until
// the function given to WithTx returns.
type Tx struct {
	conn *sqlx.Tx
}

// Get is Client.Get inside the transaction.
func (t *Tx) Get(ctx context.Context, dest any, query Query) error {
	return get(ctx, t.conn, dest, query)
}

// Select is Client.Select inside the transaction.
func (t *Tx) Select(ctx context.Context, dest any, query Query) error {
	return choose(ctx, t.conn, dest, query)
}

// Exec is Client.Exec inside the transaction.
func (t *Tx) Exec(ctx context.Context, query Query) (sql.Result, error) {
	return exec(ctx, t.conn, query)
}

// WithTx runs a function in one transaction, so it can read a row, decide, and then
// write. It commits when run returns nil. When run returns an error or panics, it rolls
// back everything run did, and returns that error or carries on panicking.
//
// To hold a row still between the read and the write, read it with FOR UPDATE.
//
// When two transactions each wait for the other, MySQL undoes one of them so that the
// other can finish. WithTx then runs that one again, up to three times in all. So run
// must be fit to start over: it does nothing that a rollback wouldn't undo.
func (c *Client) WithTx(ctx context.Context, run func(tx *Tx) error) (err error) {
	const attempts = 3
	for range attempts {
		if err = c.runTx(ctx, run); !deadlocked(err) {
			return err
		}
	}
	return err
}

func deadlocked(err error) bool {
	var refused *mysql.MySQLError
	return errors.As(err, &refused) && refused.Number == 1213
}

func (c *Client) runTx(ctx context.Context, run func(tx *Tx) error) (err error) {
	tx, err := c.conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	// Also rolls back if run panics. After Commit, database/sql returns ErrTxDone.
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rollbackErr))
		}
	}()
	if err = run(&Tx{conn: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// Violates says whether MySQL refused a write because of this constraint: a foreign key,
// a unique key or a check, by its name in the schema. It turns a refusal into an answer,
// such as "that name is taken", without a query that asks first.
func Violates(err error, constraint string) bool {
	var refused *mysql.MySQLError
	return errors.As(err, &refused) && strings.Contains(refused.Message, constraint)
}

func get(ctx context.Context, conn sqlx.QueryerContext, dest any, query Query) error {
	statement, err := queries.Load(query.Filepath)
	if err != nil {
		return err
	}
	return sqlx.GetContext(ctx, conn, dest, statement, query.Args...)
}

func choose(ctx context.Context, conn sqlx.QueryerContext, dest any, query Query) error {
	statement, err := queries.Load(query.Filepath)
	if err != nil {
		return err
	}
	return sqlx.SelectContext(ctx, conn, dest, statement, query.Args...)
}

func exec(ctx context.Context, conn sqlx.ExecerContext, query Query) (sql.Result, error) {
	statement, err := queries.Load(query.Filepath)
	if err != nil {
		return nil, err
	}
	return conn.ExecContext(ctx, statement, query.Args...)
}

// ExecMulti executes statements sequentially in one transaction. Results are
// returned only after a successful commit; any failure is returned to the caller.
func (c *Client) ExecMulti(ctx context.Context, queries []Query) ([]sql.Result, error) {
	var results []sql.Result
	err := c.WithTx(ctx, func(tx *Tx) error {
		results = nil // there are some already if this is a second attempt
		for _, query := range queries {
			result, err := tx.Exec(ctx, query)
			if err != nil {
				return err
			}
			results = append(results, result)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

// ExecInsertQuery executes an initial insert and subsequent statements atomically.
// needID[i] prepends the first insert ID to queries[i+1]'s arguments. The queries
// and their argument slices are never modified. No ID is returned on failure.
func (c *Client) ExecInsertQuery(ctx context.Context, queries []Query, needID []bool) (int64, error) {
	if len(queries) == 0 {
		return 0, errors.New("no queries provided")
	}
	if len(queries) != len(needID)+1 {
		return 0, errors.New("needID must have one entry for each query after the first")
	}
	var insertID int64
	err := c.WithTx(ctx, func(tx *Tx) error {
		result, err := tx.Exec(ctx, queries[0])
		if err != nil {
			return err
		}
		insertID, err = result.LastInsertId()
		if err != nil {
			return err
		}
		for i, query := range queries[1:] {
			if needID[i] {
				query.Args = append([]any{insertID}, query.Args...)
			}
			if _, err := tx.Exec(ctx, query); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return insertID, nil
}
