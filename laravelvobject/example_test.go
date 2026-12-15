package laravelvobject_test

import (
	"fmt"
	"strings"

	"github.com/bowerbird-si/laravel-go-vobject"
	"github.com/bowerbird-si/laravel-go-vobject/laravelvobject"
)

func ExampleCalendarDownload() {
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Example//App//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:demo@example.test\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260110T090000Z\r\nSUMMARY:Demo\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		panic(err)
	}
	res, err := laravelvobject.CalendarDownload(cal, "demo.ics", laravelvobject.WithMethod("PUBLISH"))
	if err != nil {
		panic(err)
	}
	fmt.Println(res.Header.Get("Content-Type"))
	fmt.Println(res.Header.Get("Content-Disposition"))
	// Output:
	// text/calendar; charset=utf-8; method=PUBLISH
	// attachment; filename="demo.ics"
}
