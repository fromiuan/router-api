package utils

import (
	"math/rand"
	"time"
)

func GetDayStart(day int) time.Time {
	tm, _ := time.ParseInLocation(time.DateOnly, time.Now().AddDate(0, 0, day).Format(time.DateOnly), time.Local)
	return tm
}

func GetRetryBackoff(times int) time.Duration {
	if times < 0 {
		times = 0
	}
	bk := []time.Duration{time.Millisecond * 50, time.Millisecond * 300, time.Millisecond * 500, time.Second * 5, time.Second * 10}
	if times < len(bk) {
		return bk[times]
	}
	return bk[len(bk)-1]
}

func GetDayExpire(day int) time.Duration {
	return time.Duration(day*24)*time.Hour + time.Duration(rand.Intn(24))*time.Hour
}

func GetHourExpire(hour int) time.Duration {
	return time.Duration(hour)*time.Hour + time.Duration(rand.Intn(60))*time.Minute
}

func GetMinuteExpire(minute int) time.Duration {
	return time.Duration(minute)*time.Minute + time.Duration(rand.Intn(60))*time.Second
}

func GetTodayExpire() time.Duration {
	tm, _ := time.ParseInLocation(time.DateOnly, time.Now().AddDate(0, 0, 1).Format(time.DateOnly), time.Local)
	return tm.Sub(time.Now()) + time.Duration(rand.Intn(60))*time.Minute
}

func Max[T int | int32 | int64 | float32 | float64](num, maxNum T) T {
	if num < maxNum {
		return maxNum
	}
	return num
}
