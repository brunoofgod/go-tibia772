// Código gerado a partir do DWARF e das tabelas FlagNames, TypeAttributeNames,
// TypeAttributeFlags e InstanceAttributeFlags do bin/game; não edite à mão.
// Gerador: specs/tools/gen_item_enums.py.

package item

// Flag é uma propriedade de um tipo de objeto (Flags = {…} em objects.srv).
//
// origin: FLAG (objects.c), 66 valores
type Flag int32

const (
	FlagBank               Flag = 0  // BANK
	FlagClip               Flag = 1  // CLIP
	FlagBottom             Flag = 2  // BOTTOM
	FlagTop                Flag = 3  // TOP
	FlagContainer          Flag = 4  // CONTAINER
	FlagChest              Flag = 5  // CHEST
	FlagCumulative         Flag = 6  // CUMULATIVE
	FlagUseEvent           Flag = 7  // USEEVENT
	FlagChangeUse          Flag = 8  // CHANGEUSE
	FlagForceUse           Flag = 9  // FORCEUSE
	FlagMultiUse           Flag = 10 // MULTIUSE
	FlagDistUse            Flag = 11 // DISTUSE
	FlagMovementEvent      Flag = 12 // MOVEMENTEVENT
	FlagCollisionEvent     Flag = 13 // COLLISIONEVENT
	FlagSeparationEvent    Flag = 14 // SEPARATIONEVENT
	FlagKey                Flag = 15 // KEY
	FlagKeyDoor            Flag = 16 // KEYDOOR
	FlagNameDoor           Flag = 17 // NAMEDOOR
	FlagLevelDoor          Flag = 18 // LEVELDOOR
	FlagQuestDoor          Flag = 19 // QUESTDOOR
	FlagBed                Flag = 20 // BED
	FlagFood               Flag = 21 // FOOD
	FlagRune               Flag = 22 // RUNE
	FlagInformation        Flag = 23 // INFORMATION
	FlagText               Flag = 24 // TEXT
	FlagWrite              Flag = 25 // WRITE
	FlagWriteOnce          Flag = 26 // WRITEONCE
	FlagLiquidContainer    Flag = 27 // LIQUIDCONTAINER
	FlagLiquidSource       Flag = 28 // LIQUIDSOURCE
	FlagLiquidPool         Flag = 29 // LIQUIDPOOL
	FlagTeleportAbsolute   Flag = 30 // TELEPORTABSOLUTE
	FlagTeleportRelative   Flag = 31 // TELEPORTRELATIVE
	FlagUnpass             Flag = 32 // UNPASS
	FlagUnmove             Flag = 33 // UNMOVE
	FlagUnthrow            Flag = 34 // UNTHROW
	FlagUnlay              Flag = 35 // UNLAY
	FlagAvoid              Flag = 36 // AVOID
	FlagMagicField         Flag = 37 // MAGICFIELD
	FlagRestrictLevel      Flag = 38 // RESTRICTLEVEL
	FlagRestrictProfession Flag = 39 // RESTRICTPROFESSION
	FlagTake               Flag = 40 // TAKE
	FlagHang               Flag = 41 // HANG
	FlagHookSouth          Flag = 42 // HOOKSOUTH
	FlagHookEast           Flag = 43 // HOOKEAST
	FlagRotate             Flag = 44 // ROTATE
	FlagDestroy            Flag = 45 // DESTROY
	FlagClothes            Flag = 46 // CLOTHES
	FlagSkillBoost         Flag = 47 // SKILLBOOST
	FlagProtection         Flag = 48 // PROTECTION
	FlagLight              Flag = 49 // LIGHT
	FlagRopeSpot           Flag = 50 // ROPESPOT
	FlagCorpse             Flag = 51 // CORPSE
	FlagExpire             Flag = 52 // EXPIRE
	FlagExpireStop         Flag = 53 // EXPIRESTOP
	FlagWearOut            Flag = 54 // WEAROUT
	FlagWeapon             Flag = 55 // WEAPON
	FlagShield             Flag = 56 // SHIELD
	FlagBow                Flag = 57 // BOW
	FlagThrow              Flag = 58 // THROW
	FlagWand               Flag = 59 // WAND
	FlagAmmo               Flag = 60 // AMMO
	FlagArmor              Flag = 61 // ARMOR
	FlagHeight             Flag = 62 // HEIGHT
	FlagDisguise           Flag = 63 // DISGUISE
	FlagShowDetail         Flag = 64 // SHOWDETAIL
	FlagSpecial            Flag = 65 // SPECIALOBJECT
)

// NumFlags é o número de flags (FLAGS do original).
const NumFlags = 66

// TypeAttribute é um valor numérico de um tipo de objeto (Attributes = {…}).
//
// origin: TYPEATTRIBUTE (objects.c), 62 valores
type TypeAttribute int32

const (
	AttrWaypoints               TypeAttribute = 0  // WAYPOINTS
	AttrCapacity                TypeAttribute = 1  // CAPACITY
	AttrChangeTarget            TypeAttribute = 2  // CHANGETARGET
	AttrKeyDoorTarget           TypeAttribute = 3  // KEYDOORTARGET
	AttrNameDoorTarget          TypeAttribute = 4  // NAMEDOORTARGET
	AttrLevelDoorTarget         TypeAttribute = 5  // LEVELDOORTARGET
	AttrQuestDoorTarget         TypeAttribute = 6  // QUESTDOORTARGET
	AttrNutrition               TypeAttribute = 7  // NUTRITION
	AttrInformationType         TypeAttribute = 8  // INFORMATIONTYPE
	AttrFontSize                TypeAttribute = 9  // FONTSIZE
	AttrMaxLength               TypeAttribute = 10 // MAXLENGTH
	AttrMaxLengthOnce           TypeAttribute = 11 // MAXLENGTHONCE
	AttrSourceLiquidType        TypeAttribute = 12 // SOURCELIQUIDTYPE
	AttrAbsTeleportEffect       TypeAttribute = 13 // ABSTELEPORTEFFECT
	AttrRelTeleportDisplacement TypeAttribute = 14 // RELTELEPORTDISPLACEMENT
	AttrRelTeleportEffect       TypeAttribute = 15 // RELTELEPORTEFFECT
	AttrAvoidDamageTypes        TypeAttribute = 16 // AVOIDDAMAGETYPES
	AttrMinimumLevel            TypeAttribute = 17 // MINIMUMLEVEL
	AttrProfessions             TypeAttribute = 18 // PROFESSIONS
	AttrWeight                  TypeAttribute = 19 // WEIGHT
	AttrRotateTarget            TypeAttribute = 20 // ROTATETARGET
	AttrDestroyTarget           TypeAttribute = 21 // DESTROYTARGET
	AttrBodyPosition            TypeAttribute = 22 // BODYPOSITION
	AttrSkillNumber             TypeAttribute = 23 // SKILLNUMBER
	AttrSkillModification       TypeAttribute = 24 // SKILLMODIFICATION
	AttrProtectionDamageTypes   TypeAttribute = 25 // PROTECTIONDAMAGETYPES
	AttrDamageReduction         TypeAttribute = 26 // DAMAGEREDUCTION
	AttrBrightness              TypeAttribute = 27 // BRIGHTNESS
	AttrLightColor              TypeAttribute = 28 // LIGHTCOLOR
	AttrCorpseType              TypeAttribute = 29 // CORPSETYPE
	AttrTotalExpireTime         TypeAttribute = 30 // TOTALEXPIRETIME
	AttrExpireTarget            TypeAttribute = 31 // EXPIRETARGET
	AttrTotalUses               TypeAttribute = 32 // TOTALUSES
	AttrWearOutTarget           TypeAttribute = 33 // WEAROUTTARGET
	AttrWeaponType              TypeAttribute = 34 // WEAPONTYPE
	AttrWeaponAttackValue       TypeAttribute = 35 // WEAPONATTACKVALUE
	AttrWeaponDefendValue       TypeAttribute = 36 // WEAPONDEFENDVALUE
	AttrShieldDefendValue       TypeAttribute = 37 // SHIELDDEFENDVALUE
	AttrBowRange                TypeAttribute = 38 // BOWRANGE
	AttrBowAmmoType             TypeAttribute = 39 // BOWAMMOTYPE
	AttrThrowRange              TypeAttribute = 40 // THROWRANGE
	AttrThrowAttackValue        TypeAttribute = 41 // THROWATTACKVALUE
	AttrThrowDefendValue        TypeAttribute = 42 // THROWDEFENDVALUE
	AttrThrowMissile            TypeAttribute = 43 // THROWMISSILE
	AttrThrowSpecialEffect      TypeAttribute = 44 // THROWSPECIALEFFECT
	AttrThrowEffectStrength     TypeAttribute = 45 // THROWEFFECTSTRENGTH
	AttrThrowFragility          TypeAttribute = 46 // THROWFRAGILITY
	AttrWandRange               TypeAttribute = 47 // WANDRANGE
	AttrWandManaConsumption     TypeAttribute = 48 // WANDMANACONSUMPTION
	AttrWandAttackStrength      TypeAttribute = 49 // WANDATTACKSTRENGTH
	AttrWandAttackVariation     TypeAttribute = 50 // WANDATTACKVARIATION
	AttrWandDamageType          TypeAttribute = 51 // WANDDAMAGETYPE
	AttrWandMissile             TypeAttribute = 52 // WANDMISSILE
	AttrAmmoType                TypeAttribute = 53 // AMMOTYPE
	AttrAmmoAttackValue         TypeAttribute = 54 // AMMOATTACKVALUE
	AttrAmmoMissile             TypeAttribute = 55 // AMMOMISSILE
	AttrAmmoSpecialEffect       TypeAttribute = 56 // AMMOSPECIALEFFECT
	AttrAmmoEffectStrength      TypeAttribute = 57 // AMMOEFFECTSTRENGTH
	AttrArmorValue              TypeAttribute = 58 // ARMORVALUE
	AttrElevation               TypeAttribute = 59 // ELEVATION
	AttrDisguiseTarget          TypeAttribute = 60 // DISGUISETARGET
	AttrMeaning                 TypeAttribute = 61 // MEANING
)

// NumTypeAttributes é o número de atributos de tipo (TYPEATTRIBUTES).
const NumTypeAttributes = 62

// InstanceAttribute é um valor guardado em cada instância de objeto.
//
// origin: INSTANCEATTRIBUTE (objects.c), 18 valores
type InstanceAttribute int32

const (
	InstanceContent                InstanceAttribute = 0  // CONTENT
	InstanceChestQuestNumber       InstanceAttribute = 1  // CHESTQUESTNUMBER
	InstanceAmount                 InstanceAttribute = 2  // AMOUNT
	InstanceKeyNumber              InstanceAttribute = 3  // KEYNUMBER
	InstanceKeyholeNumber          InstanceAttribute = 4  // KEYHOLENUMBER
	InstanceDoorLevel              InstanceAttribute = 5  // DOORLEVEL
	InstanceDoorQuestNumber        InstanceAttribute = 6  // DOORQUESTNUMBER
	InstanceDoorQuestValue         InstanceAttribute = 7  // DOORQUESTVALUE
	InstanceCharges                InstanceAttribute = 8  // CHARGES
	InstanceTextString             InstanceAttribute = 9  // TEXTSTRING
	InstanceEditor                 InstanceAttribute = 10 // EDITOR
	InstanceContainerLiquidType    InstanceAttribute = 11 // CONTAINERLIQUIDTYPE
	InstancePoolLiquidType         InstanceAttribute = 12 // POOLLIQUIDTYPE
	InstanceAbsTeleportDestination InstanceAttribute = 13 // ABSTELEPORTDESTINATION
	InstanceResponsible            InstanceAttribute = 14 // RESPONSIBLE
	InstanceRemainingExpireTime    InstanceAttribute = 15 // REMAININGEXPIRETIME
	InstanceSavedExpireTime        InstanceAttribute = 16 // SAVEDEXPIRETIME
	InstanceRemainingUses          InstanceAttribute = 17 // REMAININGUSES
)

// NumInstanceAttributes é o número de atributos de instância (INSTANCEATTRIBUTES).
const NumInstanceAttributes = 18

// SpecialMeaning identifica um tipo de objeto com papel fixo nas regras
// (moedas, depot, sangue, campos mágicos…), marcado com o atributo Meaning.
//
// origin: SPECIALMEANING (objects.c)
type SpecialMeaning int32

const (
	MeaningMoneyOne                  SpecialMeaning = 1  // MONEY_ONE
	MeaningMoneyHundred              SpecialMeaning = 2  // MONEY_HUNDRED
	MeaningMoneyTenThousand          SpecialMeaning = 3  // MONEY_TENTHOUSAND
	MeaningInventoryRightHand        SpecialMeaning = 10 // INVENTORY_RIGHTHAND
	MeaningInventoryLeftHand         SpecialMeaning = 11 // INVENTORY_LEFTHAND
	MeaningInventoryBodyMale         SpecialMeaning = 12 // INVENTORY_BODY_MALE
	MeaningInventoryBodyFemale       SpecialMeaning = 13 // INVENTORY_BODY_FEMALE
	MeaningInventoryContainer        SpecialMeaning = 14 // INVENTORY_CONTAINER
	MeaningInventoryFood             SpecialMeaning = 15 // INVENTORY_FOOD
	MeaningDepotLocker               SpecialMeaning = 20 // DEPOT_LOCKER
	MeaningDepotChest                SpecialMeaning = 21 // DEPOT_CHEST
	MeaningParcelNew                 SpecialMeaning = 22 // PARCEL_NEW
	MeaningParcelStamped             SpecialMeaning = 23 // PARCEL_STAMPED
	MeaningParcelLabel               SpecialMeaning = 24 // PARCEL_LABEL
	MeaningLetterNew                 SpecialMeaning = 25 // LETTER_NEW
	MeaningLetterStamped             SpecialMeaning = 26 // LETTER_STAMPED
	MeaningBloodSplash               SpecialMeaning = 30 // BLOOD_SPLASH
	MeaningBloodPool                 SpecialMeaning = 31 // BLOOD_POOL
	MeaningRuneBlank                 SpecialMeaning = 40 // RUNE_BLANK
	MeaningMagicFieldFireDangerous   SpecialMeaning = 41 // MAGICFIELD_FIRE_DANGEROUS
	MeaningMagicFieldFireHarmless    SpecialMeaning = 42 // MAGICFIELD_FIRE_HARMLESS
	MeaningMagicFieldPoisonDangerous SpecialMeaning = 43 // MAGICFIELD_POISON_DANGEROUS
	MeaningMagicFieldPoisonHarmless  SpecialMeaning = 44 // MAGICFIELD_POISON_HARMLESS
	MeaningMagicFieldEnergyDangerous SpecialMeaning = 45 // MAGICFIELD_ENERGY_DANGEROUS
	MeaningMagicFieldEnergyHarmless  SpecialMeaning = 46 // MAGICFIELD_ENERGY_HARMLESS
	MeaningMagicFieldMagicWall       SpecialMeaning = 47 // MAGICFIELD_MAGICWALL
	MeaningMagicFieldRushwood        SpecialMeaning = 48 // MAGICFIELD_RUSHWOOD
)

// maxMeaning é o maior SpecialMeaning aceito (SPECIALMEANINGS do original).
const maxMeaning = 49

// flagNames são os nomes aceitos em objects.srv (FlagNames[66][20]).
var flagNames = [NumFlags]string{
	"Bank",
	"Clip",
	"Bottom",
	"Top",
	"Container",
	"Chest",
	"Cumulative",
	"UseEvent",
	"ChangeUse",
	"ForceUse",
	"MultiUse",
	"DistUse",
	"MovementEvent",
	"CollisionEvent",
	"SeparationEvent",
	"Key",
	"KeyDoor",
	"NameDoor",
	"LevelDoor",
	"QuestDoor",
	"Bed",
	"Food",
	"Rune",
	"Information",
	"Text",
	"Write",
	"WriteOnce",
	"LiquidContainer",
	"LiquidSource",
	"LiquidPool",
	"TeleportAbsolute",
	"TeleportRelative",
	"Unpass",
	"Unmove",
	"Unthrow",
	"Unlay",
	"Avoid",
	"MagicField",
	"RestrictLevel",
	"RestrictProfession",
	"Take",
	"Hang",
	"HookSouth",
	"HookEast",
	"Rotate",
	"Destroy",
	"Clothes",
	"SkillBoost",
	"Protection",
	"Light",
	"RopeSpot",
	"Corpse",
	"Expire",
	"ExpireStop",
	"WearOut",
	"Weapon",
	"Shield",
	"Bow",
	"Throw",
	"Wand",
	"Ammo",
	"Armor",
	"Height",
	"Disguise",
	"ShowDetail",
	"Special",
}

// typeAttributeNames são os nomes aceitos em objects.srv (TypeAttributeNames[62][30]).
var typeAttributeNames = [NumTypeAttributes]string{
	"Waypoints",
	"Capacity",
	"ChangeTarget",
	"KeydoorTarget",
	"NamedoorTarget",
	"LeveldoorTarget",
	"QuestdoorTarget",
	"Nutrition",
	"InformationType",
	"FontSize",
	"MaxLength",
	"MaxLengthOnce",
	"SourceLiquidType",
	"AbsTeleportEffect",
	"RelTeleportDisplacement",
	"RelTeleportEffect",
	"AvoidDamageTypes",
	"MinimumLevel",
	"Professions",
	"Weight",
	"RotateTarget",
	"DestroyTarget",
	"BodyPosition",
	"SkillNumber",
	"SkillModification",
	"ProtectionDamageTypes",
	"DamageReduction",
	"Brightness",
	"LightColor",
	"CorpseType",
	"TotalExpireTime",
	"ExpireTarget",
	"TotalUses",
	"WearoutTarget",
	"WeaponType",
	"WeaponAttackValue",
	"WeaponDefendValue",
	"ShieldDefendValue",
	"BowRange",
	"BowAmmoType",
	"ThrowRange",
	"ThrowAttackValue",
	"ThrowDefendValue",
	"ThrowMissile",
	"ThrowSpecialEffect",
	"ThrowEffectStrength",
	"ThrowFragility",
	"WandRange",
	"WandManaConsumption",
	"WandAttackStrength",
	"WandAttackVariation",
	"WandDamageType",
	"WandMissile",
	"AmmoType",
	"AmmoAttackValue",
	"AmmoMissile",
	"AmmoSpecialEffect",
	"AmmoEffectStrength",
	"ArmorValue",
	"Elevation",
	"DisguiseTarget",
	"Meaning",
}

// typeAttributeFlags é a flag que um tipo precisa ter para que o atributo
// seja lido (TypeAttributeFlags[62]).
//
// QUIRK: Meaning depende de Bank (0), não de Special.
var typeAttributeFlags = [NumTypeAttributes]Flag{
	FlagBank,               // AttrWaypoints
	FlagContainer,          // AttrCapacity
	FlagChangeUse,          // AttrChangeTarget
	FlagKeyDoor,            // AttrKeyDoorTarget
	FlagNameDoor,           // AttrNameDoorTarget
	FlagLevelDoor,          // AttrLevelDoorTarget
	FlagQuestDoor,          // AttrQuestDoorTarget
	FlagFood,               // AttrNutrition
	FlagInformation,        // AttrInformationType
	FlagText,               // AttrFontSize
	FlagWrite,              // AttrMaxLength
	FlagWriteOnce,          // AttrMaxLengthOnce
	FlagLiquidSource,       // AttrSourceLiquidType
	FlagTeleportAbsolute,   // AttrAbsTeleportEffect
	FlagTeleportRelative,   // AttrRelTeleportDisplacement
	FlagTeleportRelative,   // AttrRelTeleportEffect
	FlagAvoid,              // AttrAvoidDamageTypes
	FlagRestrictLevel,      // AttrMinimumLevel
	FlagRestrictProfession, // AttrProfessions
	FlagTake,               // AttrWeight
	FlagRotate,             // AttrRotateTarget
	FlagDestroy,            // AttrDestroyTarget
	FlagClothes,            // AttrBodyPosition
	FlagSkillBoost,         // AttrSkillNumber
	FlagSkillBoost,         // AttrSkillModification
	FlagProtection,         // AttrProtectionDamageTypes
	FlagProtection,         // AttrDamageReduction
	FlagLight,              // AttrBrightness
	FlagLight,              // AttrLightColor
	FlagCorpse,             // AttrCorpseType
	FlagExpire,             // AttrTotalExpireTime
	FlagExpire,             // AttrExpireTarget
	FlagWearOut,            // AttrTotalUses
	FlagWearOut,            // AttrWearOutTarget
	FlagWeapon,             // AttrWeaponType
	FlagWeapon,             // AttrWeaponAttackValue
	FlagWeapon,             // AttrWeaponDefendValue
	FlagShield,             // AttrShieldDefendValue
	FlagBow,                // AttrBowRange
	FlagBow,                // AttrBowAmmoType
	FlagThrow,              // AttrThrowRange
	FlagThrow,              // AttrThrowAttackValue
	FlagThrow,              // AttrThrowDefendValue
	FlagThrow,              // AttrThrowMissile
	FlagThrow,              // AttrThrowSpecialEffect
	FlagThrow,              // AttrThrowEffectStrength
	FlagThrow,              // AttrThrowFragility
	FlagWand,               // AttrWandRange
	FlagWand,               // AttrWandManaConsumption
	FlagWand,               // AttrWandAttackStrength
	FlagWand,               // AttrWandAttackVariation
	FlagWand,               // AttrWandDamageType
	FlagWand,               // AttrWandMissile
	FlagAmmo,               // AttrAmmoType
	FlagAmmo,               // AttrAmmoAttackValue
	FlagAmmo,               // AttrAmmoMissile
	FlagAmmo,               // AttrAmmoSpecialEffect
	FlagAmmo,               // AttrAmmoEffectStrength
	FlagArmor,              // AttrArmorValue
	FlagHeight,             // AttrElevation
	FlagDisguise,           // AttrDisguiseTarget
	FlagBank,               // AttrMeaning
}

// instanceAttributeFlags é a flag que dá a um tipo cada atributo de
// instância (InstanceAttributeFlags[18]).
var instanceAttributeFlags = [NumInstanceAttributes]Flag{
	FlagContainer,        // InstanceContent
	FlagChest,            // InstanceChestQuestNumber
	FlagCumulative,       // InstanceAmount
	FlagKey,              // InstanceKeyNumber
	FlagKeyDoor,          // InstanceKeyholeNumber
	FlagLevelDoor,        // InstanceDoorLevel
	FlagQuestDoor,        // InstanceDoorQuestNumber
	FlagQuestDoor,        // InstanceDoorQuestValue
	FlagRune,             // InstanceCharges
	FlagText,             // InstanceTextString
	FlagText,             // InstanceEditor
	FlagLiquidContainer,  // InstanceContainerLiquidType
	FlagLiquidPool,       // InstancePoolLiquidType
	FlagTeleportAbsolute, // InstanceAbsTeleportDestination
	FlagMagicField,       // InstanceResponsible
	FlagExpire,           // InstanceRemainingExpireTime
	FlagExpireStop,       // InstanceSavedExpireTime
	FlagWearOut,          // InstanceRemainingUses
}
