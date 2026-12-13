package seed

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"project/internal/domain/entity"
)

func Restaurant() entity.RestaurantInput {
	name := "Claude Monet"
	description := "Ресторан французской и европейской кухни. Завтраки, сезонные блюда и десерты."
	address := "Москва, ул. Демонстрационная, д. 12"
	return entity.RestaurantInput{
		Name: &name, Description: &description, Address: &address,
		Contacts: []entity.ContactInput{
			{Type: "phone", Value: "+7 (000) 000-00-01"},
			{Type: "phone", Value: "+7 (000) 000-00-02"},
			{Type: "email", Value: "booking@claude-monet.example"},
			{Type: "website", Value: "https://claude-monet.example"},
		},
		WorkingTime: []entity.WorkingHours{
			{DayOfWeek: 1, OpenTime: "09:00", CloseTime: "23:00"},
			{DayOfWeek: 2, OpenTime: "09:00", CloseTime: "23:00"},
			{DayOfWeek: 3, OpenTime: "09:00", CloseTime: "23:00"},
			{DayOfWeek: 4, OpenTime: "09:00", CloseTime: "23:00"},
			{DayOfWeek: 5, OpenTime: "09:00", CloseTime: "23:30"},
			{DayOfWeek: 6, OpenTime: "10:00", CloseTime: "23:30"},
			{DayOfWeek: 7, OpenTime: "10:00", CloseTime: "22:00"},
		},
	}
}

func ValidateRestaurant(in entity.RestaurantInput) error {
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" || in.Address == nil || strings.TrimSpace(*in.Address) == "" {
		return errors.New("seed.restaurant batch 1: missing name or address")
	}
	if len(in.Contacts) == 0 || len(in.WorkingTime) != 7 {
		return errors.New("seed.restaurant batch 1: expected contacts and seven working days")
	}
	for i, c := range in.Contacts {
		if strings.TrimSpace(c.Type) == "" || strings.TrimSpace(c.Value) == "" {
			return fmt.Errorf("seed.restaurant batch 1 contact %d: missing type or value", i+1)
		}
	}
	var seen [8]bool
	for i, d := range in.WorkingTime {
		if d.DayOfWeek < 1 || d.DayOfWeek > 7 || seen[d.DayOfWeek] {
			return fmt.Errorf("seed.restaurant batch 1 schedule row %d: invalid or duplicate day %d", i+1, d.DayOfWeek)
		}
		seen[d.DayOfWeek] = true
		open, errOpen := time.Parse("15:04", d.OpenTime)
		closeAt, errClose := time.Parse("15:04", d.CloseTime)
		if errOpen != nil || errClose != nil || !open.Before(closeAt) {
			return fmt.Errorf("seed.restaurant batch 1 schedule row %d: invalid hours", i+1)
		}
	}
	return nil
}
