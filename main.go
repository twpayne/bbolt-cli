package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/goccy/go-yaml"
	"github.com/urfave/cli/v3"
	"go.etcd.io/bbolt"
)

type Config struct {
	databases []string
	buckets   []string
	format    string
	output    string
}

func NewConfig() *Config {
	return &Config{
		format: "json",
	}
}

func (c *Config) Command() *cli.Command {
	databaseArgument := &cli.StringArgs{
		Name:        "database",
		Destination: &c.databases,
		Min:         1,
		Max:         1,
	}
	bucketArgument := &cli.StringArgs{
		Name:        "bucket",
		Destination: &c.buckets,
		Min:         1,
		Max:         1,
	}
	return &cli.Command{
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "format",
				Aliases:     []string{"f"},
				Destination: &c.format,
				Value:       c.format,
			},
			&cli.StringFlag{
				Name:        "output",
				Aliases:     []string{"o"},
				Destination: &c.output,
				Value:       c.output,
			},
		},
		Commands: []*cli.Command{
			{
				Name: "delete-bucket",
				Arguments: []cli.Argument{
					databaseArgument,
					bucketArgument,
				},
				Action: c.makeActionWithDB(c.DeleteBucket),
			},
			{
				Name: "dump",
				Arguments: []cli.Argument{
					databaseArgument,
				},
				Action: c.makeActionWithDB(c.Dump),
			},
			{
				Name: "dump-bucket",
				Arguments: []cli.Argument{
					databaseArgument,
					bucketArgument,
				},
				Action: c.makeActionWithDB(c.DumpBucket),
			},
			{
				Name: "list-buckets",
				Arguments: []cli.Argument{
					databaseArgument,
				},
				Action: c.makeActionWithDB(c.ListBuckets),
			},
		},
	}
}

func (c *Config) DeleteBucket(ctx context.Context, cmd *cli.Command, db *bbolt.DB) error {
	return db.Update(func(tx *bbolt.Tx) error {
		for _, bucket := range c.buckets {
			if err := tx.DeleteBucket([]byte(bucket)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *Config) Dump(ctx context.Context, cmd *cli.Command, db *bbolt.DB) error {
	result, err := dbToMap(db)
	if err != nil {
		return err
	}
	return c.formatOutput(result)
}

func (c *Config) DumpBucket(ctx context.Context, cmd *cli.Command, db *bbolt.DB) error {
	result := make(map[string]string)
	if err := db.View(func(tx *bbolt.Tx) error {
		return bucketToMap(result, tx.Bucket([]byte(c.buckets[0])))
	}); err != nil {
		return err
	}
	return c.formatOutput(result)
}

func (c *Config) ListBuckets(ctx context.Context, cmd *cli.Command, db *bbolt.DB) error {
	var result []string
	if err := db.View(func(tx *bbolt.Tx) error {
		return tx.ForEach(func(name []byte, bucket *bbolt.Bucket) error {
			result = append(result, string(name))
			return nil
		})
	}); err != nil {
		return err
	}
	return c.formatOutput(result)
}

func (c *Config) makeActionWithDB(f func(context.Context, *cli.Command, *bbolt.DB) error) func(context.Context, *cli.Command) error {
	return func(ctx context.Context, cmd *cli.Command) error {
		db, err := bbolt.Open(c.databases[0], 0o666, &bbolt.Options{})
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		return f(ctx, cmd, db)
	}
}

func (c *Config) formatOutput(result any) error {
	var outputWriter *os.File
	if c.output == "" || c.output == "-" {
		outputWriter = os.Stdout
	} else {
		var err error
		outputWriter, err = os.Create(c.output)
		if err != nil {
			return err
		}
		defer func() { _ = outputWriter.Close() }()
	}

	switch c.format {
	case "json":
		encoder := json.NewEncoder(outputWriter)
		encoder.SetIndent("", "  ")
		return encoder.Encode(result)
	case "yaml":
		return yaml.NewEncoder(outputWriter).Encode(result)
	default:
		return fmt.Errorf("%s: unknown format", c.format)
	}
}

func dbToMap(db *bbolt.DB) (map[string]map[string]string, error) {
	result := make(map[string]map[string]string)
	if err := db.View(func(tx *bbolt.Tx) error {
		return txToMap(result, tx)
	}); err != nil {
		return nil, err
	}
	return result, nil
}

func txToMap(result map[string]map[string]string, tx *bbolt.Tx) error {
	return tx.ForEach(func(name []byte, b *bbolt.Bucket) error {
		bucketResult := make(map[string]string)
		if err := bucketToMap(bucketResult, b); err != nil {
			return err
		}
		result[string(name)] = bucketResult
		return nil
	})
}

func bucketToMap(result map[string]string, bucket *bbolt.Bucket) error {
	return bucket.ForEach(func(key, value []byte) error {
		result[string(key)] = string(value)
		return nil
	})
}

func main() {
	if err := NewConfig().Command().Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
