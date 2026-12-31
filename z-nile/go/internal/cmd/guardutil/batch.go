package guardutil

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"znile/internal/gitx"
)

// BatchBlobsTimeout bounds one streamed `git cat-file --batch` read; generous, since `metrics` reads every ledger of the tracker in one call.
const BatchBlobsTimeout = 5 * time.Minute

var batchHeaderRe = regexp.MustCompile(`^[0-9a-fA-F]+ ([a-zA-Z]+) (\d+)$`)

// BatchBlobs reads the blobs named by specs (`<rev>:<path>`) in one streamed `git cat-file --batch` process run in dir
// with env, under BatchBlobsTimeout. A spec git cannot resolve, or one that names no blob, is left out of the map. When git
// fails after it started, the error comes back with the blobs read before the failure.
func BatchBlobs(ctx context.Context, dir string, env []string, specs []string) (map[string]string, error) {
	out := make(map[string]string, len(specs))
	if len(specs) == 0 {
		return out, nil
	}
	if objs, found, ok := gitx.ReadObjects(ctx, dir, env, specs); ok {
		for i, spec := range specs {
			if found[i] && objs[i].Type == "blob" {
				out[spec] = string(objs[i].Data)
			}
		}
		return out, nil
	}
	err := streamCatFileBatch(ctx, dir, env, specs, func(spec string, data []byte) {
		out[spec] = string(data)
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

// StreamBlobs reads the blobs named by specs (`<rev>:<path>`) one object at a time, invoking fn for each blob without
// retaining all bodies in memory. It uses gitx.ReaderFor when a session reader is active, else streams `git cat-file --batch`.
func StreamBlobs(ctx context.Context, dir string, env []string, specs []string, fn func(spec string, data []byte)) error {
	if len(specs) == 0 {
		return nil
	}
	if r := gitx.ReaderFor(ctx, gitx.ReaderOptions{Dir: dir, Env: env}); r != nil {
		for _, spec := range specs {
			obj, ok, err := r.Read(spec)
			if err != nil {
				return err
			}
			if ok && obj.Type == "blob" {
				fn(spec, obj.Data)
			}
		}
		return nil
	}
	return streamCatFileBatch(ctx, dir, env, specs, fn)
}

func streamCatFileBatch(ctx context.Context, dir string, env []string, specs []string, fn func(spec string, data []byte)) error {
	gitBin, err := gitx.LookGitInEnv(dir, env)
	if err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, BatchBlobsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitBin, "cat-file", "--batch")
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdinPipe.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		defer stdinPipe.Close()
		_, _ = io.WriteString(stdinPipe, strings.Join(specs, "\n")+"\n")
	}()

	reader := bufio.NewReader(stdoutPipe)
	for _, key := range specs {
		headerLine, rerr := reader.ReadString('\n')
		if rerr != nil {
			break
		}
		m := batchHeaderRe.FindStringSubmatch(strings.TrimSuffix(headerLine, "\n"))
		if m == nil {
			continue // "<spec> missing" and similar one-line answers carry no body
		}
		size, serr := strconv.Atoi(m[2])
		if serr != nil || size < 0 {
			continue
		}
		body := make([]byte, size)
		if _, rerr := io.ReadFull(reader, body); rerr != nil {
			break
		}
		// Consume the trailing newline git cat-file --batch emits after every object body.
		_, _ = reader.ReadByte()
		if m[1] == "blob" {
			fn(key, body)
		}
	}
	_, _ = io.Copy(io.Discard, reader)
	<-writeDone
	if werr := cmd.Wait(); werr != nil {
		return fmt.Errorf("git cat-file --batch failed: %w", werr)
	}
	return nil
}
