package worker

import (
	"github.com/fromiuan/router-api/internal/config"
	"log"
	"sync"
)

const (
	MaxWorkers = 4
)

type Job struct {
	TaskID  int64
	RootDir string
	Runner  RunnerInterface
}

type Worker struct {
	jobs chan Job
	wg   sync.WaitGroup
}

func New(n int) *Worker {
	if n < 1 {
		n = 1
	}
	w := &Worker{jobs: make(chan Job, 128)}
	for i := 0; i < n; i++ {
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			for job := range w.jobs {
				if err := job.Runner.RunTask(job.TaskID, job.RootDir); err != nil {
					log.Printf("run task failed: task_id=%d err=%v", job.TaskID, err)
				}
			}
		}()
	}
	return w
}

func NewWorker(cfg config.Config) *Worker {
	if cfg.Scanner.MaxWorkers > 0 {
		return New(cfg.Scanner.MaxWorkers)
	}
	return New(MaxWorkers)
}

func (w *Worker) Submit(job Job) {
	w.jobs <- job
}

func (w *Worker) Close() {
	close(w.jobs)
	w.wg.Wait()
}
