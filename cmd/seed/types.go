package main

import "time"

type options struct {
	mode      string
	seed      int64
	baseDate  time.Time
	views     int
	batchSize int
}
