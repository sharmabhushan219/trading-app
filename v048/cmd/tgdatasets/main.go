// Command tgdatasets inspects and verifies local immutable datasets.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"trading-gate-offline-data-proof/internal/datasetregistry"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var value any
	var err error
	switch os.Args[1] {
	case "list":
		fs := flag.NewFlagSet("list", flag.ExitOnError)
		root := fs.String("root", "output/datasets", "local dataset root")
		_ = fs.Parse(os.Args[2:])
		value, err = datasetregistry.List(*root)
	case "inspect", "verify":
		fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
		path := fs.String("dataset", "", "dataset directory")
		_ = fs.Parse(os.Args[2:])
		if *path == "" {
			err = fmt.Errorf("--dataset is required")
		} else {
			value = datasetregistry.Inspect(*path)
		}
	case "compare":
		fs := flag.NewFlagSet("compare", flag.ExitOnError)
		left := fs.String("left", "", "left dataset directory")
		right := fs.String("right", "", "right dataset directory")
		_ = fs.Parse(os.Args[2:])
		if *left == "" || *right == "" {
			err = fmt.Errorf("--left and --right are required")
		} else {
			value = datasetregistry.Compare(*left, *right)
		}
	case "pin":
		fs := flag.NewFlagSet("pin", flag.ExitOnError)
		dataset := fs.String("dataset", "", "dataset directory")
		output := fs.String("output", "", "new reference JSON path")
		_ = fs.Parse(os.Args[2:])
		if *dataset == "" || *output == "" {
			err = fmt.Errorf("--dataset and --output are required")
		} else {
			value, err = datasetregistry.CreateReference(*dataset, *output)
		}
	case "verify-ref":
		fs := flag.NewFlagSet("verify-ref", flag.ExitOnError)
		ref := fs.String("ref", "", "dataset reference JSON path")
		_ = fs.Parse(os.Args[2:])
		if *ref == "" {
			err = fmt.Errorf("--ref is required")
		} else {
			value, err = datasetregistry.VerifyReference(*ref)
		}
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dataset command failed:", err)
		os.Exit(1)
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(b))
	if code := resultExitCode(value); code != 0 {
		os.Exit(code)
	}
}

func resultExitCode(value any) int {
	switch v := value.(type) {
	case datasetregistry.Inspection:
		if v.Status == datasetregistry.StatusRejected {
			return 1
		}
		if v.Status == datasetregistry.StatusWarnings {
			return 2
		}
	case datasetregistry.Comparison:
		if v.Left.Status == datasetregistry.StatusRejected || v.Right.Status == datasetregistry.StatusRejected {
			return 1
		}
		if v.Left.Status == datasetregistry.StatusWarnings || v.Right.Status == datasetregistry.StatusWarnings {
			return 2
		}
	case []datasetregistry.Inspection:
		code := 0
		for _, item := range v {
			if item.Status == datasetregistry.StatusRejected {
				return 1
			}
			if item.Status == datasetregistry.StatusWarnings {
				code = 2
			}
		}
		return code
	}
	return 0
}

func usage() {
	fmt.Fprintln(os.Stderr, `Trading Gate local dataset manager

Usage:
  go run ./cmd/tgdatasets list [--root output/datasets]
  go run ./cmd/tgdatasets inspect --dataset PATH
  go run ./cmd/tgdatasets verify --dataset PATH
  go run ./cmd/tgdatasets compare --left PATH --right PATH
  go run ./cmd/tgdatasets pin --dataset PATH --output PATH.json
  go run ./cmd/tgdatasets verify-ref --ref PATH.json`)
}
