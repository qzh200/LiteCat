// Package mcnames maps Minecraft block state ids to concise Chinese display
// names, with deterministic pattern fallbacks for untranslated/modded blocks.
package mcnames

import (
	"strings"

	"litecat/internal/model"
)

var colors = map[string]string{
	"white": "白色", "orange": "橙色", "magenta": "品红色", "light_blue": "淡蓝色",
	"yellow": "黄色", "lime": "黄绿色", "pink": "粉红色", "gray": "灰色",
	"light_gray": "淡灰色", "cyan": "青色", "purple": "紫色", "blue": "蓝色",
	"brown": "棕色", "green": "绿色", "red": "红色", "black": "黑色",
}

var colorSuffixes = map[string]string{
	"wool": "羊毛", "concrete": "混凝土", "concrete_powder": "混凝土粉末",
	"terracotta": "陶瓦", "glazed_terracotta": "带釉陶瓦",
	"stained_glass": "染色玻璃", "stained_glass_pane": "染色玻璃板",
	"glass": "玻璃", "glass_pane": "玻璃板", "carpet": "地毯", "bed": "床",
	"banner": "旗帜", "wall_banner": "墙上的旗帜", "candle": "蜡烛",
	"shulker_box": "潜影盒",
}

var woods = map[string]string{
	"oak": "橡木", "spruce": "云杉木", "birch": "白桦木", "jungle": "丛林木",
	"acacia": "金合欢木", "dark_oak": "深色橡木", "mangrove": "红树木",
	"cherry": "樱花木", "bamboo": "竹", "crimson": "绯红菌", "warped": "诡异菌",
}

var treeNames = map[string]string{
	"oak": "橡树", "spruce": "云杉", "birch": "白桦", "jungle": "丛林",
	"acacia": "金合欢", "dark_oak": "深色橡树", "mangrove": "红树",
	"cherry": "樱花", "bamboo": "竹", "crimson": "绯红菌", "warped": "诡异菌",
}

var woodSuffixes = map[string]string{
	"planks": "木板", "log": "原木", "wood": "木", "stairs": "楼梯", "slab": "台阶",
	"fence": "栅栏", "fence_gate": "栅栏门", "door": "门", "trapdoor": "活板门",
	"sign": "告示牌", "wall_sign": "墙上的告示牌", "hanging_sign": "悬挂式告示牌",
	"wall_hanging_sign": "墙上的悬挂式告示牌", "button": "按钮",
	"pressure_plate": "压力板", "leaves": "树叶", "sapling": "树苗", "boat": "船",
	"chest_boat": "运输船", "mosaic": "马赛克", "stem": "菌柄", "hyphae": "菌核",
}

var exact = map[string]string{
	"air": "空气", "cave_air": "洞穴空气", "void_air": "虚空空气",
	"stone": "石头", "granite": "花岗岩", "polished_granite": "磨制花岗岩",
	"diorite": "闪长岩", "polished_diorite": "磨制闪长岩", "andesite": "安山岩",
	"polished_andesite": "磨制安山岩", "deepslate": "深板岩", "cobbled_deepslate": "深板岩圆石",
	"polished_deepslate": "磨制深板岩", "deepslate_bricks": "深板岩砖",
	"deepslate_tiles": "深板岩瓦", "cobblestone": "圆石", "mossy_cobblestone": "苔石",
	"stone_bricks": "石砖", "mossy_stone_bricks": "苔石砖", "cracked_stone_bricks": "裂纹石砖",
	"chiseled_stone_bricks": "雕纹石砖", "smooth_stone": "平滑石头", "bricks": "红砖块",
	"mud_bricks": "泥砖", "nether_bricks": "下界砖块", "red_nether_brick": "红色下界砖块",
	"end_stone_bricks": "末地石砖", "prismarine": "海晶石", "prismarine_bricks": "海晶石砖",
	"dark_prismarine": "暗海晶石", "purpur_block": "紫珀块", "purpur_pillar": "紫珀柱",
	"quartz_block": "石英块", "smooth_quartz": "平滑石英块", "chiseled_quartz_block": "錾制石英块",
	"quartz_pillar": "石英柱", "quartz_bricks": "石英砖", "sandstone": "砂岩",
	"red_sandstone": "红砂岩", "smooth_sandstone": "平滑砂岩", "smooth_red_sandstone": "平滑红砂岩",
	"cut_sandstone": "切制砂岩", "chiseled_sandstone": "錾制砂岩", "chiseled_red_sandstone": "錾制红砂岩",
	"grass_block": "草方块", "dirt": "泥土", "coarse_dirt": "砂土", "podzol": "灰化土",
	"rooted_dirt": "缠根泥土", "mycelium": "菌丝体", "dirt_path": "土径", "grass_path": "土径",
	"farmland": "耕地", "mud": "泥巴", "clay": "黏土块", "gravel": "沙砾", "sand": "沙子",
	"red_sand": "红沙", "soul_sand": "灵魂沙", "soul_soil": "灵魂土", "bedrock": "基岩",
	"obsidian": "黑曜石", "crying_obsidian": "哭泣的黑曜石", "netherrack": "下界岩",
	"blackstone": "黑石", "polished_blackstone": "磨制黑石", "basalt": "玄武岩",
	"smooth_basalt": "平滑玄武岩", "glowstone": "荧石", "shroomlight": "菌光体",
	"sea_lantern": "海晶灯", "magma_block": "岩浆块", "end_stone": "末地石",
	"ice": "冰", "packed_ice": "浮冰", "blue_ice": "蓝冰", "frosted_ice": "霜冰",
	"snow": "雪", "snow_block": "雪块", "powder_snow": "细雪", "water": "水", "lava": "熔岩",
	"bubble_column": "气泡柱", "glass": "玻璃", "glass_pane": "玻璃板", "tinted_glass": "遮光玻璃",
	"slime_block": "黏液块", "honey_block": "蜂蜜块", "iron_block": "铁块", "gold_block": "金块",
	"diamond_block": "钻石块", "emerald_block": "绿宝石块", "lapis_block": "青金石块",
	"coal_block": "煤炭块", "redstone_block": "红石块", "copper_block": "铜块",
	"netherite_block": "下界合金块", "amethyst_block": "紫水晶块", "budding_amethyst": "紫水晶母岩",
	"exposed_copper": "斑驳的铜块", "weathered_copper": "锈蚀的铜块", "oxidized_copper": "氧化的铜块",
	"cut_copper": "切制铜块", "crafting_table": "工作台", "furnace": "熔炉",
	"blast_furnace": "高炉", "smoker": "烟熏炉", "chest": "箱子", "trapped_chest": "陷阱箱",
	"ender_chest": "末影箱", "barrel": "木桶", "bookshelf": "书架", "lectern": "讲台",
	"composter": "堆肥桶", "tnt": "TNT", "target": "标靶", "hay_block": "干草块",
	"melon": "西瓜", "pumpkin": "南瓜", "carved_pumpkin": "雕刻南瓜", "jack_o_lantern": "南瓜灯",
	"cactus": "仙人掌", "bamboo": "竹子", "sugar_cane": "甘蔗", "vine": "藤蔓",
	"lily_pad": "睡莲", "moss_block": "苔藓块", "moss_carpet": "苔藓地毯",
	"torch": "火把", "wall_torch": "墙上火把", "soul_torch": "灵魂火把", "lantern": "灯笼",
	"soul_lantern": "灵魂灯笼", "campfire": "营火", "soul_campfire": "灵魂营火",
	"redstone_wire": "红石粉", "repeater": "红石中继器", "comparator": "红石比较器",
	"observer": "侦测器", "piston": "活塞", "sticky_piston": "粘性活塞", "piston_head": "活塞头",
	"dispenser": "发射器", "dropper": "投掷器", "hopper": "漏斗", "crafter": "合成器",
	"note_block": "音符盒", "jukebox": "唱片机", "enchanting_table": "附魔台",
	"redstone_torch": "红石火把", "redstone_wall_torch": "墙上红石火把", "redstone_lamp": "红石灯",
	"lever": "拉杆", "stone_button": "石按钮", "tripwire_hook": "绊线钩", "tripwire": "绊线",
	"daylight_detector": "阳光探测器", "powered_rail": "动力铁轨", "detector_rail": "探测铁轨",
	"activator_rail": "激活铁轨", "rail": "铁轨", "nether_portal": "下界传送门",
	"end_portal": "末地传送门", "end_portal_frame": "末地传送门框架", "end_rod": "末地烛",
	"spawner": "刷怪笼", "beacon": "信标", "conduit": "潮涌核心", "scaffolding": "脚手架",
	"flower_pot": "花盆", "ladder": "梯子", "vine_leaves": "藤蔓",
	"poppy": "虞美人", "rose_bush": "玫瑰丛", "dandelion": "蒲公英", "sunflower": "向日葵",
	"lilac": "丁香", "peony": "牡丹", "brown_mushroom": "棕色蘑菇", "red_mushroom": "红色蘑菇",
	"brown_mushroom_block": "棕色蘑菇方块", "red_mushroom_block": "红色蘑菇方块",
	"wither_rose": "凋零玫瑰", "grass": "矮草", "short_grass": "矮草", "tall_grass": "高草丛",
	"fern": "蕨", "large_fern": "大型蕨", "dead_bush": "枯萎的灌木",
	"blue_orchid": "兰花", "allium": "绒球葱", "azure_bluet": "蓝花美耳草",
	"red_tulip": "红色郁金香", "orange_tulip": "橙色郁金香", "white_tulip": "白色郁金香",
	"pink_tulip": "粉红色郁金香", "oxeye_daisy": "滨菊", "cornflower": "矢车菊",
	"lily_of_the_valley": "铃兰", "torchflower": "火把花", "pitcher_plant": "瓶子草",
	"terracotta": "陶瓦", "hardened_clay": "陶瓦", "calcite": "方解石", "tuff": "凝灰岩",
	"tuff_bricks": "凝灰岩砖", "polished_tuff": "磨制凝灰岩", "dripstone_block": "滴水石块",
	"pointed_dripstone": "滴水石锥", "sculk": "幽匿块", "sculk_catalyst": "幽匿催发体",
	"sculk_sensor": "幽匿感测体", "sculk_shrieker": "幽匿尖啸体", "sculk_vein": "幽匿脉络",
	"concrete": "混凝土", "concrete_powder": "混凝土粉末",
	"white_bed": "白色床", "red_bed": "红色床",
	"chain": "锁链", "bell": "钟", "brewing_stand": "酿造台",
	"cauldron": "炼药锅", "anvil": "铁砧", "grindstone": "砂轮", "stonecutter": "切石机",
	"loom": "织布机", "cartography_table": "制图台", "fletching_table": "制箭台",
	"smithing_table": "锻造台", "beehive": "蜂箱", "bee_nest": "蜂巢",
	"respawn_anchor": "重生锚", "lodestone": "磁石", "lightning_rod": "避雷针",
	"copper_bulb": "铜灯", "copper_grate": "铜格栅", "chiseled_copper": "雕纹铜块",
}

// BlockName returns a Chinese name for a block state (property values are not
// included; callers can show technical properties separately).
func BlockName(st model.BlockState) string {
	return BlockNameByID(st.Name)
}

// BlockNameByID resolves a namespaced block id.
func BlockNameByID(name string) string {
	path := name
	ns := ""
	if i := strings.IndexByte(name, ':'); i >= 0 {
		ns, path = name[:i], name[i+1:]
	}
	if cn, ok := exact[path]; ok {
		return cn
	}
	if strings.HasPrefix(path, "stripped_") {
		if cn, ok := exact[strings.TrimPrefix(path, "stripped_")]; ok {
			// Try wood patterns with the stripped prefix stripped.
			if strings.Contains(cn, "原木") || strings.Contains(cn, "木") || strings.Contains(cn, "菌") {
				return "去皮" + cn
			}
		}
		base := strings.TrimPrefix(path, "stripped_")
		if w, rest, ok := splitWood(base); ok {
			if suf, ok := woodSuffixes[rest]; ok {
				return "去皮" + woods[w] + suf
			}
		}
	}
	// Dye families: <color>_<suffix>.
	for color, colorCN := range colors {
		prefix := color + "_"
		if strings.HasPrefix(path, prefix) {
			rest := strings.TrimPrefix(path, prefix)
			if suffixCN, ok := colorSuffixes[rest]; ok {
				if rest == "wool" {
					return colorCN + "羊毛"
				}
				return colorCN + suffixCN
			}
		}
	}
	// Wood families: <wood>_<suffix>.
	if w, rest, ok := splitWood(path); ok {
		if suffixCN, ok := woodSuffixes[rest]; ok {
			if rest == "leaves" || rest == "sapling" {
				if tree, ok := treeNames[w]; ok {
					return tree + suffixCN
				}
			}
			return woods[w] + suffixCN
		}
	}
	// Material shape suffixes: smooth_stone_slab -> 平滑石头 + 台阶.
	shapeSuffixes := []struct{ suffix, cn string }{
		{"_stairs", "楼梯"}, {"_slab", "台阶"}, {"_wall", "墙"},
		{"_fence_gate", "栅栏门"}, {"_fence", "栅栏"}, {"_trapdoor", "活板门"},
		{"_door", "门"}, {"_pressure_plate", "压力板"}, {"_button", "按钮"},
		{"_wall_sign", "墙上的告示牌"}, {"_sign", "告示牌"},
	}
	for _, s := range shapeSuffixes {
		if !strings.HasSuffix(path, s.suffix) {
			continue
		}
		stem := strings.TrimSuffix(path, s.suffix)
		for _, cand := range []string{stem, stem + "s", stem + "es"} {
			if cn, ok := exact[cand]; ok {
				return cn + s.cn
			}
		}
	}
	if strings.HasPrefix(path, "waxed_") {
		return "涂蜡" + BlockNameByID(strings.TrimPrefix(path, "waxed_"))
	}
	if strings.HasPrefix(path, "cobbled_") {
		if cn, ok := exact[strings.TrimPrefix(path, "cobbled_")]; ok {
			return "裂纹" + cn
		}
	}
	if strings.Contains(path, "glazed_terracotta") {
		for color, colorCN := range colors {
			if strings.HasPrefix(path, color+"_glazed_terracotta") {
				return colorCN + "带釉陶瓦"
			}
		}
	}
	// Unknown/modded block: keep the path readable.
	if ns != "" && ns != "minecraft" {
		return ns + ":" + path
	}
	return path
}

func splitWood(path string) (wood, rest string, ok bool) {
	for w := range woods {
		if strings.HasPrefix(path, w+"_") {
			return w, strings.TrimPrefix(path, w+"_"), true
		}
	}
	return "", "", false
}
