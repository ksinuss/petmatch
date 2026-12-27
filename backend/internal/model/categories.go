package model

// PetCategoryLabels is shared by validation, preferences and AI catalog search.
// "other" remains supported for any domestic species not explicitly listed.
var PetCategoryLabels = map[string]string{
	"dog": "Собака", "cat": "Кошка", "rabbit": "Кролик", "guinea_pig": "Морская свинка",
	"hamster": "Хомяк", "rat": "Крыса", "mouse": "Мышь", "chinchilla": "Шиншилла",
	"degu": "Дегу", "ferret": "Хорёк", "hedgehog": "Ёж", "bird": "Птица",
	"fish": "Рыбка", "turtle": "Черепаха", "reptile": "Рептилия", "amphibian": "Земноводное",
	"invertebrate": "Беспозвоночное", "mini_pig": "Мини-пиг", "other": "Другой питомец",
}

func IsPetCategory(value string) bool {
	_, ok := PetCategoryLabels[value]
	return ok
}
