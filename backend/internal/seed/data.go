package seed

// Static reference data for the demo catalog. Real game titles and Steam
// CDN artwork make the store look like Eneba; sellers are fictional.

type platformSeed struct {
	Slug, Name string
	Device     string // shown in the SKU title: "Elden Ring (PC) Steam Key GLOBAL"
	KeyLabel   string // "Steam Key", "Xbox Live Key", …
}

var platforms = []platformSeed{
	{"steam", "Steam", "PC", "Steam Key"},
	{"xbox", "Xbox", "Xbox Series X|S", "Xbox Live Key"},
	{"psn", "PlayStation", "PS5", "PSN Key"},
	{"nintendo", "Nintendo", "Nintendo Switch", "Nintendo eShop Key"},
	{"ea-app", "EA App", "PC", "EA App Key"},
	{"ubisoft", "Ubisoft Connect", "PC", "Ubisoft Connect Key"},
	{"battlenet", "Battle.net", "PC", "Battle.net Key"},
}

type regionSeed struct {
	Slug, Name, Label, Note string
}

var regions = []regionSeed{
	{"global", "Global", "GLOBAL", "Can be activated worldwide."},
	{"europe", "Europe", "EUROPE", "Can be activated in Europe only."},
	{"north-america", "North America", "NORTH AMERICA", "Can be activated in the United States and Canada only."},
	{"united-kingdom", "United Kingdom", "UNITED KINGDOM", "Can be activated in the United Kingdom only."},
}

var sellers = []struct {
	Name     string
	Rating   float64
	Sales    int
	JoinedAt string
}{
	{"PixelVault", 4.9, 182340, "2018-03-12"},
	{"KeyHarbor", 4.8, 96410, "2019-07-01"},
	{"GameNest", 4.7, 54220, "2020-01-20"},
	{"LootLantern", 4.6, 31870, "2020-11-05"},
	{"CodeCrate", 4.9, 12750, "2021-06-14"},
	{"NorthStar Keys", 4.4, 8930, "2022-02-28"},
	{"BlueFox Games", 4.2, 4410, "2023-04-09"},
	{"Arcadia Market", 4.5, 1260, "2024-09-30"},
}

// gameSeed is one game. Each entry in Editions becomes its own product
// (SKU) with the same game_group, e.g. "steam/global", "xbox/europe".
type gameSeed struct {
	Title      string
	SteamAppID int // 0 = no Steam artwork (cover_url stays NULL)
	Kind       string
	Genre      string
	MSRP       int // EUR cents
	Release    string
	Popularity int
	Aliases    []string
	Editions   []string
}

var games = []gameSeed{
	{"Elden Ring", 1245620, "game", "rpg", 5999, "2022-02-25", 98, []string{"er"}, []string{"steam/global", "steam/europe", "xbox/global", "psn/europe"}},
	{"Cyberpunk 2077", 1091500, "game", "rpg", 5999, "2020-12-10", 95, []string{"cp2077", "cyberpunk"}, []string{"steam/global", "steam/europe", "xbox/europe", "psn/europe"}},
	{"Grand Theft Auto V", 271590, "game", "action", 2999, "2015-04-14", 99, []string{"gta", "gta 5", "gta v", "gtav"}, []string{"steam/global", "steam/europe", "xbox/global", "psn/europe"}},
	{"Red Dead Redemption 2", 1174180, "game", "action", 5999, "2019-12-05", 94, []string{"rdr2", "red dead 2"}, []string{"steam/global", "steam/europe", "xbox/global"}},
	{"The Witcher 3: Wild Hunt", 292030, "game", "rpg", 2999, "2015-05-18", 90, []string{"witcher 3", "tw3"}, []string{"steam/global", "xbox/europe"}},
	{"Baldur's Gate 3", 1086940, "game", "rpg", 5999, "2023-08-03", 97, []string{"bg3", "baldurs gate"}, []string{"steam/global", "steam/europe", "xbox/global"}},
	{"Hogwarts Legacy", 990080, "game", "rpg", 5999, "2023-02-10", 88, []string{"harry potter"}, []string{"steam/global", "steam/europe", "xbox/global", "psn/europe"}},
	{"Stardew Valley", 413150, "game", "indie", 1399, "2016-02-26", 86, nil, []string{"steam/global", "nintendo/europe"}},
	{"Hades", 1145360, "game", "indie", 2450, "2020-09-17", 80, nil, []string{"steam/global", "nintendo/europe"}},
	{"Hades II", 1145350, "game", "indie", 2950, "2025-09-25", 82, []string{"hades 2"}, []string{"steam/global"}},
	{"Terraria", 105600, "game", "indie", 999, "2011-05-16", 84, nil, []string{"steam/global"}},
	{"Sekiro: Shadows Die Twice", 814380, "game", "action", 5999, "2019-03-22", 78, []string{"sekiro"}, []string{"steam/global", "xbox/global"}},
	{"Dark Souls III", 374320, "game", "rpg", 5999, "2016-04-11", 76, []string{"ds3", "dark souls 3"}, []string{"steam/global", "steam/europe"}},
	{"Monster Hunter: World", 582010, "game", "action", 2999, "2018-08-09", 74, []string{"mhw"}, []string{"steam/global"}},
	{"Monster Hunter Rise", 1446780, "game", "action", 3999, "2022-01-12", 70, []string{"mhr"}, []string{"steam/global", "nintendo/europe"}},
	{"Hollow Knight", 367520, "game", "indie", 1499, "2017-02-24", 83, nil, []string{"steam/global", "nintendo/europe"}},
	{"Celeste", 504230, "game", "indie", 1999, "2018-01-25", 66, nil, []string{"steam/global"}},
	{"Rust", 252490, "game", "survival", 3999, "2018-02-08", 81, nil, []string{"steam/global", "steam/europe"}},
	{"Subnautica", 264710, "game", "survival", 2999, "2018-01-23", 72, nil, []string{"steam/global", "xbox/global"}},
	{"It Takes Two", 1426210, "game", "adventure", 3999, "2021-03-26", 79, nil, []string{"steam/global", "ea-app/global", "xbox/global"}},
	{"Sea of Thieves", 1172620, "game", "adventure", 3999, "2020-06-03", 77, []string{"sot"}, []string{"steam/global", "xbox/global"}},
	{"Forza Horizon 5", 1551360, "game", "racing", 5999, "2021-11-09", 87, []string{"fh5", "forza 5"}, []string{"steam/global", "xbox/global", "xbox/europe"}},
	{"Forza Horizon 4", 1293830, "game", "racing", 4999, "2021-03-09", 60, []string{"fh4", "forza 4"}, []string{"steam/global"}},
	{"Starfield", 1716740, "game", "rpg", 6999, "2023-09-06", 73, nil, []string{"steam/global", "xbox/global"}},
	{"Fallout 4", 377160, "game", "rpg", 1999, "2015-11-10", 75, []string{"fo4"}, []string{"steam/global", "xbox/europe"}},
	{"The Elder Scrolls V: Skyrim Special Edition", 489830, "game", "rpg", 3999, "2016-10-28", 85, []string{"skyrim", "tes 5", "tes v"}, []string{"steam/global", "xbox/global", "nintendo/europe"}},
	{"DOOM Eternal", 782330, "game", "shooter", 3999, "2020-03-20", 71, []string{"doom"}, []string{"steam/global", "xbox/global"}},
	{"Resident Evil 4", 2050650, "game", "horror", 3999, "2023-03-24", 80, []string{"re4"}, []string{"steam/global", "steam/europe", "psn/europe"}},
	{"Resident Evil Village", 1196590, "game", "horror", 3999, "2021-05-07", 68, []string{"re8", "re village"}, []string{"steam/global"}},
	{"Sons of the Forest", 1326470, "game", "survival", 2899, "2023-02-23", 69, nil, []string{"steam/global"}},
	{"Lethal Company", 1966720, "game", "horror", 999, "2023-10-23", 74, nil, []string{"steam/global"}},
	{"Palworld", 1623730, "game", "survival", 2899, "2024-01-19", 78, nil, []string{"steam/global", "xbox/global"}},
	{"Helldivers 2", 553850, "game", "shooter", 3999, "2024-02-08", 83, []string{"helldivers"}, []string{"steam/global", "psn/europe"}},
	{"Black Myth: Wukong", 2358720, "game", "action", 5999, "2024-08-20", 86, []string{"wukong"}, []string{"steam/global", "steam/europe"}},
	{"Cities: Skylines", 255710, "game", "strategy", 2799, "2015-03-10", 62, nil, []string{"steam/global"}},
	{"Sid Meier's Civilization VI", 289070, "game", "strategy", 5999, "2016-10-21", 70, []string{"civ 6", "civ vi", "civilization 6"}, []string{"steam/global", "steam/europe"}},
	{"Euro Truck Simulator 2", 227300, "game", "simulation", 1999, "2012-10-18", 77, []string{"ets2"}, []string{"steam/global"}},
	{"Dying Light 2 Stay Human", 534380, "game", "action", 5999, "2022-02-04", 67, []string{"dl2", "dying light 2"}, []string{"steam/global", "xbox/europe"}},
	{"Assassin's Creed Valhalla", 2208920, "game", "action", 5999, "2020-11-10", 72, []string{"ac valhalla", "acv"}, []string{"ubisoft/global", "ubisoft/europe", "xbox/global"}},
	{"Call of Duty: Modern Warfare III", 2519060, "game", "shooter", 6999, "2023-11-10", 84, []string{"cod", "mw3", "cod mw3"}, []string{"steam/global", "battlenet/global", "xbox/global"}},
	{"EA SPORTS FC 24", 2195250, "game", "sports", 6999, "2023-09-29", 82, []string{"fc24", "fifa 24", "fifa"}, []string{"ea-app/global", "xbox/global", "psn/europe"}},
	{"God of War", 1593500, "game", "action", 4999, "2022-01-14", 85, []string{"gow"}, []string{"steam/global", "steam/europe"}},
	{"Marvel's Spider-Man Remastered", 1817070, "game", "action", 5999, "2022-08-12", 79, []string{"spiderman", "spider man"}, []string{"steam/global"}},
	{"Ghost of Tsushima DIRECTOR'S CUT", 2215430, "game", "action", 5999, "2024-05-16", 81, []string{"got", "ghost of tsushima"}, []string{"steam/global", "steam/europe"}},
	{"Horizon Zero Dawn Complete Edition", 1151640, "game", "action", 4999, "2020-08-07", 66, []string{"hzd", "horizon"}, []string{"steam/global"}},
	{"Persona 5 Royal", 1687950, "game", "rpg", 5999, "2022-10-21", 74, []string{"p5r", "persona 5"}, []string{"steam/global", "xbox/global", "nintendo/europe"}},
	{"Diablo IV", 2344520, "game", "rpg", 6999, "2023-06-06", 80, []string{"diablo 4", "d4"}, []string{"battlenet/global", "battlenet/europe", "steam/global", "xbox/global"}},
	{"Street Fighter 6", 1364780, "game", "fighting", 5999, "2023-06-02", 65, []string{"sf6"}, []string{"steam/global", "psn/europe"}},
	{"TEKKEN 8", 1778820, "game", "fighting", 6999, "2024-01-26", 67, []string{"tekken"}, []string{"steam/global"}},
	{"Lies of P", 1627720, "game", "action", 5999, "2023-09-19", 64, nil, []string{"steam/global", "xbox/global"}},
	{"ARMORED CORE VI FIRES OF RUBICON", 1888160, "game", "action", 5999, "2023-08-25", 63, []string{"ac6", "armored core 6"}, []string{"steam/global"}},
	{"Satisfactory", 526870, "game", "simulation", 3899, "2024-09-10", 76, nil, []string{"steam/global"}},
	{"Valheim", 892970, "game", "survival", 1999, "2021-02-02", 73, nil, []string{"steam/global", "xbox/global"}},
	{"No Man's Sky", 275850, "game", "adventure", 5799, "2016-08-12", 69, []string{"nms"}, []string{"steam/global", "steam/europe", "nintendo/europe"}},
	{"Deep Rock Galactic", 548430, "game", "shooter", 2999, "2020-05-13", 71, []string{"drg"}, []string{"steam/global", "xbox/global"}},
	{"Phasmophobia", 739630, "game", "horror", 1999, "2020-09-18", 72, nil, []string{"steam/global"}},
	{"Dead by Daylight", 381210, "game", "horror", 1999, "2016-06-14", 68, []string{"dbd"}, []string{"steam/global", "xbox/global"}},
	{"Tom Clancy's Rainbow Six Siege", 359550, "game", "shooter", 1999, "2015-12-01", 74, []string{"r6", "r6s", "rainbow six"}, []string{"ubisoft/global", "steam/global", "xbox/europe"}},

	// DLC, gift cards and subscriptions round out the "kind" filter.
	{"Cyberpunk 2077: Phantom Liberty", 2138330, "dlc", "rpg", 2999, "2023-09-26", 70, []string{"phantom liberty"}, []string{"steam/global", "xbox/global"}},
	{"Elden Ring: Shadow of the Erdtree", 2778580, "dlc", "rpg", 3999, "2024-06-21", 75, []string{"sote", "erdtree"}, []string{"steam/global", "steam/europe"}},
	{"Steam Gift Card 20 EUR", 0, "gift_card", "gift_card", 2000, "", 90, []string{"steam wallet"}, []string{"steam/europe"}},
	{"Steam Gift Card 50 EUR", 0, "gift_card", "gift_card", 5000, "", 80, []string{"steam wallet"}, []string{"steam/europe"}},
	{"PlayStation Store Gift Card 25 EUR", 0, "gift_card", "gift_card", 2500, "", 75, []string{"psn card", "psn wallet"}, []string{"psn/europe"}},
	{"Nintendo eShop Card 25 EUR", 0, "gift_card", "gift_card", 2500, "", 60, []string{"eshop"}, []string{"nintendo/europe"}},
	{"Xbox Game Pass Ultimate 1 Month", 0, "subscription", "subscription", 1799, "", 92, []string{"gpu", "game pass"}, []string{"xbox/global", "xbox/europe"}},
	{"PlayStation Plus Essential 3 Months", 0, "subscription", "subscription", 2499, "", 70, []string{"ps plus", "psn plus"}, []string{"psn/europe"}},
}

var genreBlurb = map[string]string{
	"rpg":          "a sprawling role-playing adventure full of choices, loot and character builds",
	"action":       "a fast, cinematic action game built around tight combat",
	"indie":        "a much-loved indie title with tight design and a lot of heart",
	"survival":     "a survival game about gathering, building and staying alive, solo or with friends",
	"adventure":    "an adventure to explore with friends or on your own",
	"racing":       "an open-world racing game with hundreds of cars",
	"shooter":      "a high-intensity shooter for solo and online play",
	"horror":       "a horror game designed to keep you on edge",
	"strategy":     "a deep strategy game where every decision shapes your empire",
	"simulation":   "a relaxing, detailed simulation you can sink hundreds of hours into",
	"sports":       "the latest instalment of the world's biggest football series",
	"fighting":     "a competitive fighting game with a deep roster",
	"gift_card":    "a digital gift card that adds funds to your wallet instantly",
	"subscription": "a subscription that unlocks online play and a rotating library of games",
}

// Hand-picked homepage collections (slug → game titles in display order).
var collectionSeeds = []struct {
	Slug, Name string
	Titles     []string
}{
	{"top-rpg", "Top RPGs", []string{"Baldur's Gate 3", "Elden Ring", "Cyberpunk 2077", "The Witcher 3: Wild Hunt", "Persona 5 Royal", "Diablo IV", "Starfield", "The Elder Scrolls V: Skyrim Special Edition", "Dark Souls III", "Fallout 4"}},
	{"indie-gems", "Indie gems", []string{"Hades", "Hollow Knight", "Stardew Valley", "Celeste", "Terraria", "Hades II", "Lethal Company"}},
}
