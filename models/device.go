package models

import "time"

// DeviceToken is an FCM registration token of a phone that receives alarm pushes.
type DeviceToken struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Token     string    `gorm:"uniqueIndex;not null;size:512" json:"token"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName overrides the default table name.
func (DeviceToken) TableName() string {
	return "device_tokens"
}

// DeviceRequest is the JSON body sent by the mobile app to register itself.
type DeviceRequest struct {
	Token string `json:"token" binding:"required"`
}
