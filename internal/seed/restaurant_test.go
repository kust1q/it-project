package seed

import "testing"

func TestSeedRestaurantValidation(t *testing.T) {
	in := Restaurant()
	if err := ValidateRestaurant(in); err != nil {
		t.Fatal(err)
	}
	in.Contacts[0].Value = " "
	if err := ValidateRestaurant(in); err == nil {
		t.Fatal("accepted empty contact")
	}
	in = Restaurant()
	in.WorkingTime[6].DayOfWeek = 1
	if err := ValidateRestaurant(in); err == nil {
		t.Fatal("accepted duplicate day")
	}
	in = Restaurant()
	in.WorkingTime[0].CloseTime = "08:00"
	if err := ValidateRestaurant(in); err == nil {
		t.Fatal("accepted invalid hours")
	}
}
