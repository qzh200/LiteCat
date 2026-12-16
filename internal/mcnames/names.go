package mcnames

import "strings"
import "litecat/internal/model"
import "litecat/internal/modres"

func table(s string) map[string]string {
	m := make(map[string]string)
	for _, f := range strings.Fields(s) {
		if k, v, _ := strings.Cut(f, "="); v != "" {
			m[k] = v
		}
	}
	return m
}

var colors = table(`white=白色 orange=橙色 magenta=品红色 light_blue=淡蓝色 yellow=黄色 lime=黄绿色 pink=粉红色 gray=灰色 light_gray=淡灰色 cyan=青色 purple=紫色 blue=蓝色 brown=棕色 green=绿色 red=红色 black=黑色`)
var colorSuffixes = table(`wool=羊毛 concrete=混凝土 concrete_powder=混凝土粉末 terracotta=陶瓦 glazed_terracotta=带釉陶瓦 stained_glass=染色玻璃 stained_glass_pane=染色玻璃板 glass=玻璃 glass_pane=玻璃板 carpet=地毯 bed=床 banner=旗帜 wall_banner=墙上的旗帜
candle=蜡烛 shulker_box=潜影盒`)
var woods = table(`oak=橡木 spruce=云杉木 birch=白桦木 jungle=丛林木 acacia=金合欢木 dark_oak=深色橡木 mangrove=红树木 cherry=樱花木 bamboo=竹 crimson=绯红菌 warped=诡异菌`)
var treeNames = table(`oak=橡树 spruce=云杉 birch=白桦 jungle=丛林 acacia=金合欢 dark_oak=深色橡树 mangrove=红树 cherry=樱花 bamboo=竹 crimson=绯红菌 warped=诡异菌`)
var woodSuffixes = table(`planks=木板 log=原木 wood=木 stairs=楼梯 slab=台阶 fence=栅栏 fence_gate=栅栏门 door=门 trapdoor=活板门 sign=告示牌 wall_sign=墙上的告示牌 hanging_sign=悬挂式告示牌 wall_hanging_sign=墙上的悬挂式告示牌 button=按钮 pressure_plate=压力板 leaves=树叶
sapling=树苗 boat=船 chest_boat=运输船 mosaic=马赛克 stem=菌柄 hyphae=菌核`)
var exact = table(`air=空气 cave_air=洞穴空气 void_air=虚空空气 stone=石头 granite=花岗岩 polished_granite=磨制花岗岩 diorite=闪长岩 polished_diorite=磨制闪长岩 andesite=安山岩 polished_andesite=磨制安山岩 deepslate=深板岩 cobbled_deepslate=深板岩圆石 polished_deepslate=磨制深板岩 deepslate_bricks=深板岩砖 deepslate_tiles=深板岩瓦 cobblestone=圆石 mossy_cobblestone=苔石
stone_bricks=石砖 mossy_stone_bricks=苔石砖 cracked_stone_bricks=裂纹石砖 chiseled_stone_bricks=雕纹石砖 smooth_stone=平滑石头 bricks=红砖块 mud_bricks=泥砖 nether_bricks=下界砖块 red_nether_brick=红色下界砖块 end_stone_bricks=末地石砖 prismarine=海晶石 prismarine_bricks=海晶石砖 dark_prismarine=暗海晶石 purpur_block=紫珀块 purpur_pillar=紫珀柱
quartz_block=石英块 smooth_quartz=平滑石英块 chiseled_quartz_block=錾制石英块 quartz_pillar=石英柱 quartz_bricks=石英砖 sandstone=砂岩 red_sandstone=红砂岩 smooth_sandstone=平滑砂岩 smooth_red_sandstone=平滑红砂岩 cut_sandstone=切制砂岩 chiseled_sandstone=錾制砂岩 chiseled_red_sandstone=錾制红砂岩 grass_block=草方块 dirt=泥土 coarse_dirt=砂土
podzol=灰化土 rooted_dirt=缠根泥土 mycelium=菌丝体 dirt_path=土径 grass_path=土径 farmland=耕地 mud=泥巴 clay=黏土块 gravel=沙砾 sand=沙子 red_sand=红沙 soul_sand=灵魂沙 soul_soil=灵魂土 bedrock=基岩 obsidian=黑曜石 crying_obsidian=哭泣的黑曜石 netherrack=下界岩 blackstone=黑石 polished_blackstone=磨制黑石 basalt=玄武岩 smooth_basalt=平滑玄武岩 glowstone=荧石
shroomlight=菌光体 sea_lantern=海晶灯 magma_block=岩浆块 end_stone=末地石 ice=冰 packed_ice=浮冰 blue_ice=蓝冰 frosted_ice=霜冰 snow=雪 snow_block=雪块 powder_snow=细雪 water=水 lava=熔岩 bubble_column=气泡柱 glass=玻璃 glass_pane=玻璃板 tinted_glass=遮光玻璃 slime_block=黏液块 honey_block=蜂蜜块 iron_block=铁块 gold_block=金块 diamond_block=钻石块
emerald_block=绿宝石块 lapis_block=青金石块 coal_block=煤炭块 redstone_block=红石块 copper_block=铜块 netherite_block=下界合金块 amethyst_block=紫水晶块 budding_amethyst=紫水晶母岩 exposed_copper=斑驳的铜块 weathered_copper=锈蚀的铜块 oxidized_copper=氧化的铜块 cut_copper=切制铜块 crafting_table=工作台 furnace=熔炉 blast_furnace=高炉 smoker=烟熏炉 chest=箱子
trapped_chest=陷阱箱 ender_chest=末影箱 barrel=木桶 bookshelf=书架 lectern=讲台 composter=堆肥桶 tnt=TNT target=标靶 hay_block=干草块 melon=西瓜 pumpkin=南瓜 carved_pumpkin=雕刻南瓜 jack_o_lantern=南瓜灯 cactus=仙人掌 bamboo=竹子 sugar_cane=甘蔗 vine=藤蔓 lily_pad=睡莲 moss_block=苔藓块 moss_carpet=苔藓地毯 fire=火 soul_fire=灵魂火 iron_bars=铁栏杆
iron_trapdoor=铁活板门 iron_door=铁门 iron_chain=铁链 leaf_litter=落叶 cocoa=可可豆 sweet_berry_bush=甜浆果丛 lava_cauldron=熔岩炼药锅 powder_snow_cauldron=细雪炼药锅 water_cauldron=水炼药锅 small_amethyst_bud=小型紫水晶芽 medium_amethyst_bud=中型紫水晶芽 large_amethyst_bud=大型紫水晶芽 amethyst_cluster=紫水晶簇 torch=火把 wall_torch=墙上火把
soul_torch=灵魂火把 lantern=灯笼 soul_lantern=灵魂灯笼 campfire=营火 soul_campfire=灵魂营火 redstone_wire=红石粉 repeater=红石中继器 comparator=红石比较器 observer=侦测器 piston=活塞 sticky_piston=粘性活塞 piston_head=活塞头 dispenser=发射器 dropper=投掷器 hopper=漏斗 crafter=合成器 note_block=音符盒 jukebox=唱片机 enchanting_table=附魔台 redstone_torch=红石火把
redstone_wall_torch=墙上红石火把 redstone_lamp=红石灯 lever=拉杆 stone_button=石按钮 tripwire_hook=绊线钩 tripwire=绊线 daylight_detector=阳光探测器 powered_rail=动力铁轨 detector_rail=探测铁轨 activator_rail=激活铁轨 rail=铁轨 nether_portal=下界传送门 end_portal=末地传送门 end_portal_frame=末地传送门框架 end_rod=末地烛 spawner=刷怪笼 beacon=信标 conduit=潮涌核心
scaffolding=脚手架 flower_pot=花盆 ladder=梯子 vine_leaves=藤蔓 poppy=虞美人 rose_bush=玫瑰丛 dandelion=蒲公英 sunflower=向日葵 lilac=丁香 peony=牡丹 brown_mushroom=棕色蘑菇 red_mushroom=红色蘑菇 brown_mushroom_block=棕色蘑菇方块 red_mushroom_block=红色蘑菇方块 wither_rose=凋零玫瑰 grass=矮草 short_grass=矮草 tall_grass=高草丛 fern=蕨 large_fern=大型蕨
dead_bush=枯萎的灌木 blue_orchid=兰花 allium=绒球葱 azure_bluet=蓝花美耳草 red_tulip=红色郁金香 orange_tulip=橙色郁金香 white_tulip=白色郁金香 pink_tulip=粉红色郁金香 oxeye_daisy=滨菊 cornflower=矢车菊 lily_of_the_valley=铃兰 torchflower=火把花 pitcher_plant=瓶子草 terracotta=陶瓦 hardened_clay=陶瓦 calcite=方解石 tuff=凝灰岩 tuff_bricks=凝灰岩砖
polished_tuff=磨制凝灰岩 dripstone_block=滴水石块 pointed_dripstone=滴水石锥 sculk=幽匿块 sculk_catalyst=幽匿催发体 sculk_sensor=幽匿感测体 sculk_shrieker=幽匿尖啸体 sculk_vein=幽匿脉络 concrete=混凝土 concrete_powder=混凝土粉末 white_bed=白色床 red_bed=红色床 chain=锁链 bell=钟 brewing_stand=酿造台 cauldron=炼药锅 anvil=铁砧 grindstone=砂轮 stonecutter=切石机
loom=织布机 cartography_table=制图台 fletching_table=制箭台 smithing_table=锻造台 beehive=蜂箱 bee_nest=蜂巢 respawn_anchor=重生锚 lodestone=磁石 lightning_rod=避雷针 copper_bulb=铜灯 copper_grate=铜格栅 chiseled_copper=雕纹铜块`)
var shapeSuffixes = strings.Fields("_stairs 楼梯 _slab 台阶 _wall 墙 _fence_gate 栅栏门 _fence 栅栏 _trapdoor 活板门 _door 门 _pressure_plate 压力板 _button 按钮 _wall_sign 墙上的告示牌 _sign 告示牌")
var corals = strings.Fields("tube_coral 管珊瑚 brain_coral 脑纹珊瑚 bubble_coral 气泡珊瑚 fire_coral 火珊瑚 horn_coral 鹿角珊瑚")
var coralSuffixes = map[string]string{"_block": "块", "_wall_fan": "墙扇", "_fan": "扇", "": ""}

var entityExact = table(`axolotl=美西螈 frog=青蛙 tadpole=蝌蚪 goat=山羊 sniffer=嗅探兽 warden=监守者 strider=炽足兽 panda=熊猫 parrot=鹦鹉 polar_bear=北极熊 turtle=海龟 glow_item_frame=荧光物品展示框 item_display=物品展示 block_display=方块展示 text_display=文本展示 interaction=交互实体 marker=标记 illusioner=幻术师 giant=巨人 killer_bunny=杀手兔 shulker_bullet=潜影弹 llama_spit=羊驼唾液 dragon_fireball=末影龙火球 wither_skull=凋灵之首 item=物品 experience_orb=经验球 minecart=矿车 hopper_minecart=漏斗矿车 chest_minecart=箱子矿车 furnace_minecart=熔炉矿车 tnt_minecart=TNT矿车 spawner_minecart=刷怪笼矿车 command_block_minecart=命令方块矿车 armor_stand=盔甲架 villager=村民 wandering_trader=流浪商人 zombie_villager=僵尸村民 pig=猪 cow=牛 sheep=羊 chicken=鸡 rabbit=兔子 horse=马 donkey=驴 mule=骡 skeleton_horse=骷髅马 zombie_horse=僵尸马 camel=骆驼 llama=羊驼 trader_llama=行商羊驼 wolf=狼 cat=猫 ocelot=豹猫 fox=狐狸 bee=蜜蜂 bat=蝙蝠 squid=鱿鱼 glow_squid=发光鱿鱼 dolphin=海豚 cod=鳕鱼 salmon=鲑鱼 tropical_fish=热带鱼 pufferfish=河豚 zombie=僵尸 husk=尸壳 drowned=溺尸 skeleton=骷髅 stray=流浪者 wither_skeleton=凋灵骷髅 creeper=苦力怕 spider=蜘蛛 cave_spider=洞穴蜘蛛 silverfish=蠹虫 enderman=末影人 endermite=末影螨 witch=女巫 slime=史莱姆 magma_cube=岩浆怪 blaze=烈焰人 ghast=恶魂 hoglin=疣猪兽 zoglin=僵尸疣猪兽 piglin=猪灵 piglin_brute=猪灵蛮兵 zombified_piglin=僵尸猪灵 guardian=守卫者 elder_guardian=远古守卫者 shulker=潜影贝 phantom=幻翼 pillager=掠夺者 vindicator=卫道士 evoker=唤魔者 ravager=劫掠兽 vex=恼鬼 allay=悦灵 iron_golem=铁傀儡 snow_golem=雪傀儡 breeze=旋风人 bogged=沼骷髅 boat=船 chest_boat=运输船 raft=竹筏 chest_raft=运输竹筏 item_frame=物品展示框 painting=画 leash_knot=拴绳结 arrow=箭 spectral_arrow=光灵箭 trident=三叉戟 snowball=雪球 egg=鸡蛋 ender_pearl=末影珍珠 eye_of_ender=末影之眼 firework_rocket=烟花火箭 fireball=火球 small_fireball=小火球 lightning_bolt=闪电 area_effect_cloud=区域效果云 falling_block=下落的方块 tnt=激活的TNT end_crystal=末影水晶 player=玩家`)

func EntityNameByID(name string) string {
	ns, path := "minecraft", name
	if a, b, ok := strings.Cut(name, ":"); ok {
		ns, path = a, b
	}
	if ns == "minecraft" {
		if st := modres.VanillaStore(); st != nil {
			if cn, ok := st.EntityNameLocale("minecraft", path, "zh_cn", "zh_tw"); ok {
				return cn
			}
		}
	} else if cn, ok := modres.Active().EntityName(ns, path); ok {
		return cn
	}
	if cn, ok := entityExact[path]; ok {
		return cn
	}
	if ns == "minecraft" {
		if st := modres.VanillaStore(); st != nil {
			if en, ok := st.EntityNameLocale("minecraft", path, "en_us"); ok {
				return en
			}
		}
	}
	return path
}

func BlockName(st model.BlockState) string { return BlockNameByID(st.Name) }
func BlockNameByID(name string) string {
	ns, path := "", name
	if a, b, ok := strings.Cut(name, ":"); ok {
		ns, path = a, b
	}
	if ns == "" || ns == "minecraft" {
		if st := modres.VanillaStore(); st != nil {
			if cn, ok := st.BlockNameLocale("minecraft", path, "zh_cn", "zh_tw"); ok {
				return cn
			}
		}
	}
	if ns != "" && ns != "minecraft" {
		if cn, ok := modres.Active().BlockName(ns, path); ok {
			return cn
		}
	}
	if cn, ok := exact[path]; ok {
		return cn
	}
	if base, ok := strings.CutPrefix(path, "stripped_"); ok {
		if cn, ok := exact[base]; ok && (strings.Contains(cn, "木") || strings.Contains(cn, "菌")) {
			return "去皮" + cn
		}
		if w, rest, ok := splitWood(base); ok {
			if suf, ok := woodSuffixes[rest]; ok {
				return "去皮" + woods[w] + suf
			}
		}
	}
	for color, cn := range colors {
		if rest, ok := strings.CutPrefix(path, color+"_"); ok {
			if suffixCN, ok := colorSuffixes[rest]; ok {
				return cn + suffixCN
			}
			if strings.HasPrefix(rest, "glazed_terracotta") {
				return cn + "带釉陶瓦"
			}
		}
	}
	if w, rest, ok := splitWood(path); ok {
		if suffixCN, ok := woodSuffixes[rest]; ok {
			if (rest == "leaves" || rest == "sapling") && treeNames[w] != "" {
				return treeNames[w] + suffixCN
			}
			return woods[w] + suffixCN
		}
	}
	for i := 0; i < len(shapeSuffixes); i += 2 {
		if stem, ok := strings.CutSuffix(path, shapeSuffixes[i]); ok {
			for _, cand := range []string{stem, stem + "s", stem + "es"} {
				if cn, ok := exact[cand]; ok {
					return cn + shapeSuffixes[i+1]
				}
			}
		}
	}
	if base, ok := strings.CutPrefix(path, "waxed_"); ok {
		return "涂蜡" + BlockNameByID(base)
	}
	if base, ok := strings.CutPrefix(path, "cobbled_"); ok {
		if cn, ok := exact[base]; ok {
			return "裂纹" + cn
		}
	}
	if cn, ok := coralName(path); ok {
		return cn
	}
	if base, ok := strings.CutPrefix(path, "dead_"); ok {
		if cn, ok := coralName(base); ok {
			return "失活的" + cn
		}
	}
	if ns != "" && ns != "minecraft" {
		return ns + ":" + path
	}
	return path
}
func coralName(path string) (string, bool) {
	for i := 0; i < len(corals); i += 2 {
		if rest, ok := strings.CutPrefix(path, corals[i]); ok {
			if suf, ok := coralSuffixes[rest]; ok {
				return corals[i+1] + suf, true
			}
		}
	}
	return "", false
}
func splitWood(path string) (string, string, bool) {
	for w := range woods {
		if rest, ok := strings.CutPrefix(path, w+"_"); ok {
			return w, rest, true
		}
	}
	return "", "", false
}
