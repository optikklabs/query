package explorer

type tagValueDTO struct {
	TagValue string `ch:"tag_value"`
	Count    uint64 `ch:"count"`
}

type tagKeyDTO struct {
	TagKey string `ch:"tag_key"`
}
