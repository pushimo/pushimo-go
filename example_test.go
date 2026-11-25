package pushimo_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/pushimo/pushimo-go"
)

func Example() {
	client, err := pushimo.NewClient("", pushimo.WithSource("Shop")) // "" reads PUSHIMO_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	res, err := client.Send(context.Background(), &pushimo.Notification{
		Title:     "New order #1042",
		Message:   "Maria ordered 3 items\nTotal: €84.00",
		Priority:  pushimo.PriorityHigh,
		URL:       "https://shop.example.com/admin/orders/1042",
		Metadata:  map[string]string{"order_id": "1042"},
		DedupeKey: "order-1042-created",
	})
	switch {
	case errors.Is(err, pushimo.QuotaExceededError):
		log.Print("monthly quota reached")
	case err != nil:
		log.Fatal(err)
	default:
		fmt.Println("queued", res.ID, "for", res.Devices, "phone(s)")
	}
}

func ExampleClient_Account() {
	client, err := pushimo.NewClient("")
	if err != nil {
		log.Fatal(err)
	}
	account, err := client.Account(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	for _, d := range account.Devices {
		if d.PushEnabled {
			_, err = client.Send(context.Background(), &pushimo.Notification{Source: "Scripts", Title: "Only on " + d.Name, Devices: []string{d.ID}})
			break
		}
	}
	if err != nil {
		log.Fatal(err)
	}
}
