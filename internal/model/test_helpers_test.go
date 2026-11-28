package model_test

import "docuforge-ai/internal/model"

func structToImage(id string) model.Component {
	return model.Component{ID: id, Type: "image", X: 10, Y: 10, Width: 20, Height: 20, Src: "javascript:alert(1)"}
}
