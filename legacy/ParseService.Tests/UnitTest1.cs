using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using Xunit;
using System.Linq;
using Services.Parsing;
using ParseService.Model;

namespace ParseService.Tests
{
    public class UnitTest1
    {
        //ActionParser ActionParser = new ActionParser("You");

        [Fact]
        public void HitWithCritParsed()
        {
            var input = "[Mon Feb 07 21:36:36 2022] Quelthalis crushes Zun`Muram Mordl Delt for 256 points of damage. (Critical)";

            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal("Quelthalis", pa.ActingActor);
            Assert.Equal("crushes", pa.Action);
            Assert.Equal(256, pa.Amount);
            Assert.Equal("Zun`Muram Mordl Delt", pa.TargetActor);
            Assert.Equal("(Critical)", pa.Extra);
        }

        [Theory]
        [InlineData("[Tue Apr 05 19:01:41 2022] Hexellent healed himself over time for 0 (20) hit points by Frostreaver's Blessing. (Critical)", "Hexellent", "himself", "healed", 0, 20, "(Critical)", "Frostreaver's Blessing", "Heal Over Time")]
        [InlineData("[Thu Apr 28 19:00:50 2022] Shakakhan has been healed over time for 1 (267) hit points by Paragon of Spirit IV.", null, "Shakakhan", "was healed", 1, 267, null, "Paragon of Spirit IV", "Heal Over Time")]
        [InlineData("[Thu Apr 28 19:00:42 2022] Angrylizzie has been healed over time for 2 (300) hit points by Ethereal Elixir.", null, "Angrylizzie", "was healed", 2, 300, null, "Ethereal Elixir", "Heal Over Time")]
        [InlineData("[Thu Apr 28 19:01:24 2022] Lunch healed Orenthal over time for 485 (666) hit points by Ancestral Aid III. (Critical)", "Lunch", "Orenthal", "healed", 485, 666, "(Critical)", "Ancestral Aid III", "Heal Over Time")]
        [InlineData("[Thu Apr 28 20:28:28 2022] Mcale healed Dysire over time for 300 hit points by Ethereal Elixir.", "Mcale", "Dysire", "healed", 300, null, null, "Ethereal Elixir", "Heal Over Time")]
        [InlineData("[Tue Mar 28 18:08:09 2023] Othmir Shaman healed Kaiam over time for 0 (1502) hit points by Elixir of Expiation Rk. II.", "Othmir Shaman", "Kaiam", "healed", 0, 1502, null, "Elixir of Expiation Rk. II", "Heal Over Time")]
        public void HealOverTime(string input, string actingActor, string target, string action, int amount, int? unrealized, string extra, string skill, string type)
        {
            PlayerAction pa = ActionParser.Parse(input);

            Assert.Equal(ParseMatchTypes.HealOverTime, pa.ParseMatchType);
            Assert.Equal(actingActor, pa.ActingActor);
            Assert.Equal(action, pa.Action);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(unrealized, pa.UnrealizedAmount);
            Assert.Equal(extra, pa.Extra);
            Assert.Equal(amount, pa.Amount);
            Assert.Equal(skill, pa.Skill);
            Assert.Equal(type, pa.Type);
        }
        [Theory]
        [InlineData("[Sun Mar 19 22:08:54 2023] Wuwu healed Isabelsebub for 17565 (17685) hit points by Antecedent's Intervention. (Critical)", "Wuwu")]
        //
        [InlineData("[Tue Mar 28 18:06:20 2023] Othmir Shaman healed Mycell for 0 (9742) hit points by Word of Recovery Rk. II.", "Othmir Shaman")]
        public void Heal(string input, string actingActor)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.NotEqual(ParseMatchTypes.ParseFailed, pa.ParseMatchType);
            Assert.Equal(ParseMatchTypes.Heal, pa.ParseMatchType);
            Assert.Equal(actingActor, pa.ActingActor);
        }

        [Theory]
        [InlineData("[Thu Apr 28 20:28:30 2022] Furrytoes healed itself for 5 hit points by Mark of the Blameless.", "Furrytoes", "healed", "itself", 5, "Mark of the Blameless")]
        public void ReverseDamageShield(string input, string ActingActor, string Action, string TargetActor, int Amount, string Skill)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ActingActor, pa.ActingActor);
            Assert.Equal(Action, pa.Action);
            Assert.Equal(Amount, pa.Amount);
            Assert.Equal(TargetActor, pa.TargetActor);
            Assert.Equal(Skill, pa.Skill);
            Assert.Null(pa.Extra);
        }

        [Theory]
        [InlineData("[Tue Apr 05 19:10:07 2022] A Deep Orc guard has taken 431 damage from Pyre of Mori by Zorg.", "Zorg", "A Deep Orc guard", "Damage Over Time", 431, "Pyre of Mori")]
        [InlineData("[Thu Apr 28 19:00:46 2022] Lulita has taken 75 damage by Chaotica.", null, "Lulita", "Damage Over Time", 75, "Chaotica")]
        [InlineData("[Tue Dec 21 19:18:29 2021] Gazza has taken 120 damage by Deathly Chants.", null, "Gazza", "Damage Over Time", 120, "Deathly Chants")]
        [InlineData("[Tue Dec 21 20:24:24 2021] Kodiakbrujah`s warder has taken 500 damage by Wanton Destruction.", null, "Kodiakbrujah`s warder", "Damage Over Time", 500, "Wanton Destruction")]
        [InlineData("[Tue Dec 21 20:24:58 2021] Hexellent`s pet has taken 300 damage by Swamp Breath.", null, "Hexellent`s pet", "Damage Over Time", 300, "Swamp Breath")]
        [InlineData("[Tue Jun 07 19:34:55 2022] You have taken 1452 damage from Vampiric Curse by a bloodbonded spellslinger's corpse.", "a bloodbonded spellslinger's corpse", "You", "Damage Over Time", 1452, "Vampiric Curse")]
        [InlineData("[Tue Jun 07 19:36:02 2022] You have taken 231 damage from Nightmare's Embrace by a shaded steed.", "a shaded steed", "You", "Damage Over Time", 231,  "Nightmare's Embrace")]
        [InlineData("[Tue Jun 07 19:37:45 2022] You have taken 1001 damage from Screech of Pain by a screeching bat.", "a screeching bat", "You", "Damage Over Time", 1001,  "Screech of Pain")]
        [InlineData("[Sun Jun 26 19:55:26 2022] Zi-Thuuli of the Granite Claw has taken 204 damage from Sylvan Embers by Galwod.", "Galwod", "Zi-Thuuli of the Granite Claw", "Damage Over Time", 204,  "Sylvan Embers")]
        [InlineData("[Thu Mar 30 20:01:53 2023] Venom Lord Ksathrax has taken 133 damage from your Splart Rk. II.", "YOU", "Venom Lord Ksathrax", "Damage Over Time", 133, "Splart Rk. II")]
        [InlineData("[Sat Jun 25 17:42:54 2022] You have taken 60 damage from Thunder Blast.", null, "You", "Damage Over Time", 60, "Thunder Blast")]
        public void DamageOverTime(string input, string actor, string target, string action, int amount, string skill)
        {
            PlayerAction pa = ActionParser.Parse(input);

            Assert.NotEqual(ParseMatchTypes.ParseFailed, pa.ParseMatchType);

            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(action, pa.Action);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(amount, pa.Amount);
            Assert.Equal(skill, pa.Skill);
        }

        [Fact]
        public void HitWithoutCrit_Parsed()
        {
            var input = "[Mon Feb 07 21:36:36 2022] Quelthalis crushes Zun`Muram Mordl Delt for 256 points of damage.";

            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal("Quelthalis", pa.ActingActor);
            Assert.Null(pa.Extra);
        }

        [Theory]
        [InlineData("[Thu Apr 28 20:28:28 2022] Wurzl healed himself for 4888 hit points by Ancient: Chlorobon.", "Wurzl", "healed", "himself", 4888, null, "Ancient: Chlorobon", "Direct Heal")]
        [InlineData("[Mon Feb 07 21:36:36 2022] Mycelf healed Sitama for 112 (4445) hit points by Supernal Light.", "Mycelf", "healed", "Sitama", 112, 4445, "Supernal Light", "Direct Heal")]
        [InlineData("[Thu Apr 28 19:44:48 2022] a screecher bat healed itself for 2397 hit points by Vampire Bat Lifetap.", "a screecher bat", "healed", "itself", 2397, null, "Vampire Bat Lifetap", "Direct Heal")]
        [InlineData("[Tue May 17 20:56:42 2022] Exxpress healed himself for 5 hit points by Mark of the Blameless.", "Exxpress", "healed", "himself", 5, null, "Mark of the Blameless", "Direct Heal")]
        [InlineData("[Tue May 17 19:38:43 2022] Stormfur`s pet healed itself for 8 hit points by Mark of the Blameless.", "Stormfur`s pet", "healed", "itself", 8, null, "Mark of the Blameless", "Direct Heal")]
        [InlineData("[Sun Jun 26 19:55:25 2022] Swann healed herself for 0 (157) hit points.", "Swann", "healed", "herself", 0, 157, null, "Direct Heal")]
        public void HealWithoutCrit_Parsed(string input, string ActingActor, string Action, string TargetActor, int Amount, int? UnrealizedAmount, string Skill, string Type)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ActingActor, pa.ActingActor);
            Assert.Equal(Action, pa.Action);
            Assert.Equal(Amount, pa.Amount);
            Assert.Equal(UnrealizedAmount, pa.UnrealizedAmount);
            Assert.Equal(TargetActor, pa.TargetActor);
            Assert.Equal(Skill, pa.Skill);
            Assert.Equal(Type, pa.Type);
            Assert.Null(pa.Extra);
        }

        [Fact]
        public void HealWithCrit_Parsed()
        {
            var input = "[Mon Feb 07 21:36:35 2022] Irma healed Sitama for 3412 (7601) hit points by Yoppa's Mending. (Critical)";

            PlayerAction pa = ActionParser.Parse(input);
            // Assert.Equal("Mon Feb 07 21:36:35 2022", pa.When);
            Assert.Equal("Irma", pa.ActingActor);
            Assert.Equal("healed", pa.Action);
            Assert.Equal(3412, pa.Amount);
            Assert.Equal(7601, pa.UnrealizedAmount);
            Assert.Equal("Sitama", pa.TargetActor);
            Assert.Equal("Yoppa's Mending", pa.Skill);
            Assert.Equal("(Critical)", pa.Extra);
        }

        [Fact]
        public void SkilledDamageIsParsed()
        {
            var input = "[Mon Feb 07 21:36:37 2022] You hit Zun`Muram Mordl Delt for 600 points of physical damage by Banestrike XV.";
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal("Banestrike XV", pa.Skill);
            Assert.Equal("Zun`Muram Mordl Delt", pa.TargetActor);
            Assert.Equal("hit", pa.Action);
            Assert.Equal("physical damage", pa.Type);
            Assert.Equal("You", pa.ActingActor);
            Assert.Equal(600, pa.Amount);
        }

        [Theory]
        [InlineData("[Thu Apr 28 19:44:58 2022] A screecher bat is tormented by Balzar's frost for 136 points of non-melee damage.", "Balzar", "A screecher bat", "Damage Shield", 136, "non-melee damage", "frost")]
        [InlineData("[Thu Apr 28 19:44:48 2022] A screecher bat is pierced by Flixer's thorns for 59 points of non-melee damage.", "Flixer", "A screecher bat", "Damage Shield", 59, "non-melee damage", "thorns")]
        [InlineData("[Tue May 17 19:38:43 2022] A frothing shadowmane was chilled to the bone for 45 points of non-melee damage.", "unknown", "A frothing shadowmane", "Damage Shield", 45, "non-melee damage", "chilled to the bone")]
        [InlineData("[Tue Jun 07 17:57:00 2022] Drake magus is pierced by YOUR thorns for 54 points of non-melee damage.", "YOUR", "Drake magus", "Damage Shield", 54, "non-melee damage", "thorns")]
        public void DamageShield(string input, string ActingActor, string TargetActor, string Action, int Amount, string Type, string Skill)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(Skill, pa.Skill);
            Assert.Equal(TargetActor, pa.TargetActor);
            Assert.Equal("Damage Shield", pa.Action);
            Assert.Equal(Type, pa.Type);
            Assert.Equal(ActingActor, pa.ActingActor);
            Assert.Equal(Amount, pa.Amount);
        }

        [Fact]
        public void HitWithSkill()
        {
            var input = "[Mon Feb 07 21:36:35 2022] Boibaz hit Zun`Muram Mordl Delt for 200 points of chromatic damage by Storm Blade Strike. (Critical)";
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal("Storm Blade Strike", pa.Skill);
            Assert.Equal("Zun`Muram Mordl Delt", pa.TargetActor);
            Assert.Equal("hit", pa.Action);
            Assert.Equal("chromatic damage", pa.Type);
            Assert.Equal("Boibaz", pa.ActingActor);
            Assert.Equal("(Critical)", pa.Extra);
            Assert.Equal(200, pa.Amount);
        }

        [Fact]
        public void ParseCompatSkillHitType()
        {
            var input = "[Mon Feb 07 19:34:21 2022] Kamp slashes a noc darklurch for 284 points of damage. (Critical)";
            PlayerAction pa = ActionParser.Parse(input);

            Assert.Equal("Kamp", pa.ActingActor);
            Assert.Equal("slashes", pa.Action);
            Assert.Equal("a noc darklurch", pa.TargetActor);
            Assert.Equal("damage", pa.Type);
            Assert.Equal("(Critical)", pa.Extra);
            Assert.Equal(284, pa.Amount);
        }

        [Theory]
        [InlineData("[Mon Feb 07 19:34:21 2022] Kamp slashes a noc darklurch for 284 points of damage. (Critical)", "Kamp", "a noc darklurch", "slashes", 284, "damage", "(Critical)")]
        [InlineData("[Thu Apr 28 19:40:17 2022] You punch a frothing shadowmane for 471 points of damage. (Critical)", "You", "a frothing shadowmane", "punch", 471, "damage", "(Critical)")]
        [InlineData("[Thu Apr 28 19:40:17 2022] You punch a frothing shadowmane for 613 points of damage. (Critical)", "You", "a frothing shadowmane", "punch", 613, "damage", "(Critical)")]
        [InlineData("[Tue Feb 08 21:29:28 2022] A slippery sludge hits Zygorian for 220 points of damage.", "A slippery sludge", "Zygorian", "hits", 220, "damage", null)]
        [InlineData("[Thu Apr 28 20:28:29 2022] Xena kicks Adrianna for 208 points of damage.", "Xena", "Adrianna", "kicks", 208, "damage", null)]
        [InlineData("[Thu Apr 28 20:28:28 2022] Fybbs frenzies on Adrianna for 510 points of damage.", "Fybbs", "Adrianna", "frenzies", 510, "damage", null)]
        [InlineData("[Thu Apr 28 20:28:27 2022] Krasava slashes Adrianna for 305 points of damage. (Riposte Strikethrough Critical)", "Krasava", "Adrianna", "slashes", 305, "damage", "(Riposte Strikethrough Critical)")]
        [InlineData("[Thu Apr 28 19:45:09 2022] Thea shoots a screecher bat for 195 points of damage. (Strikethrough Double Bow Shot)", "Thea", "a screecher bat", "shoots", 195, "damage", "(Strikethrough Double Bow Shot)")]
        [InlineData("[Tue May 17 19:39:23 2022] Boibaz`s warder bashes a Deep Orc guard for 22 points of damage.", "Boibaz`s warder", "a Deep Orc guard", "bashes", 22, "damage", null)]
        [InlineData("[Tue May 17 19:39:22 2022] Stormfur`s pet crushes a Deep Orc guard for 99 points of damage. (Flurry)", "Stormfur`s pet", "a Deep Orc guard", "crushes", 99, "damage", "(Flurry)")]
        [InlineData("[Tue May 17 19:39:20 2022] Boibaz`s warder hit a Deep Orc guard for 200 points of chromatic damage by Wild Spirit Strike.", "Boibaz`s warder", "a Deep Orc guard", "hit", 200, "chromatic damage", null)]
        
        public void Hits(string input, string actingActor, string target, string action, int amount, string type, string extra)
        {
            PlayerAction pa = ActionParser.Parse(input);

            Assert.NotEqual(ParseMatchTypes.ParseFailed, pa.ParseMatchType);
            
            Assert.Equal(actingActor, pa.ActingActor);
            Assert.Equal(action, pa.Action);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(type, pa.Type);
            Assert.Equal(extra, pa.Extra);
            Assert.Equal(amount, pa.Amount);
        }

        [Fact]
        public void DistantStrikeI()
        {
            var input = "[Fri Feb 18 19:05:36 2022] You hit an elder shardwurm for 1 points of magic damage by Distant Strike I.";
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal("Distant Strike I", pa.Skill);
            Assert.Equal("an elder shardwurm", pa.TargetActor);
            Assert.Equal("hit", pa.Action);
            Assert.Equal("magic damage", pa.Type);
            Assert.Equal("You", pa.ActingActor);
            Assert.Equal(1, pa.Amount);
        }

        [Theory]
        [InlineData("[Fri Feb 18 19:27:42 2022] --You have looted a Low Quality Dire Wolf Fur from a dire wolf's corpse.--", "You", "Low Quality Dire Wolf Fur", "a dire wolf's corpse", 1, ParseMatchTypes.Loot)]
        [InlineData("[Sun Feb 13 18:04:43 2022] --You have looted 2 Wurm Meat from an elder shardwurm's corpse.--", "You", "Wurm Meat", "an elder shardwurm's corpse", 2, ParseMatchTypes.Loot)]
        public void Looted(string input, string Actor, String what, string target, int amount, ParseMatchTypes matchTypes)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(Actor, pa.ActingActor);
            Assert.Equal(what, pa.What);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(amount, pa.Amount);
            Assert.Equal(matchTypes, pa.ParseMatchType);
        }

        [Theory]
        [InlineData("[Fri Feb 18 19:27:39 2022] A dire wolf tries to bite YOU, but YOU dodge!", "A dire wolf", "YOU", "bite", "YOU dodge")]
        [InlineData("[Mon Feb 07 18:53:24 2022] Blueadept tries to punch a fierce cragwalker, but misses!", "Blueadept", "a fierce cragwalker", "punch", "misses")]
        [InlineData("[Mon Feb 07 19:20:52 2022] Zyrtex tries to kick a noc darklurch, but misses!", "Zyrtex", "a noc darklurch", "kick", "misses")]
        [InlineData("[Mon Feb 07 19:34:20 2022] You try to punch a noc darklurch, but miss!", "You", "a noc darklurch", "punch", "miss")]
        [InlineData("[Tue Feb 08 21:29:28 2022] Story tries to crush a slippery sludge, but a slippery sludge parries!", "Story", "a slippery sludge", "crush", "a slippery sludge parries")]
        [InlineData("[Mon Feb 07 17:35:33 2022] Volkara tries to bite Ballshot, but Ballshot dodges!", "Volkara", "Ballshot", "bite", "Ballshot dodges")]
        [InlineData("[Thu Apr 28 20:02:39 2022] Fybbs tries to frenzy on Adrianna, but misses!", "Fybbs", "Adrianna", "frenzy", "misses")]
        [InlineData("[Thu Apr 28 19:45:09 2022] Gnomeguard tries to slash a screecher bat, but misses! (Flurry)", "Gnomeguard", "a screecher bat", "slash", "misses")]
        [InlineData("[Mon May 10 22:18:46 2021] Tolzol tries to crush Dendritic Golem, but Dendritic Golem is INVULNERABLE!", "Tolzol", "Dendritic Golem", "crush", "Dendritic Golem is INVULNERABLE")]
        [InlineData("[Tue Mar 30 16:43:54 2021] You try to crush a desert madman, but a desert madman blocks!", "You", "a desert madman", "crush", "a desert madman blocks")]
        [InlineData("[Mon Apr 26 22:40:10 2021] An ancient warden tries to hit Reisil, but Reisil blocks with his shield!", "An ancient warden", "Reisil", "hit", "Reisil blocks with his shield")]
        [InlineData("[Sun Mar 21 00:11:31 2021] A carrion bat tries to bite YOU, but YOU block with your shield!", "A carrion bat", "YOU", "bite", "YOU block with your shield")]
        [InlineData("[Mon Apr 26 14:51:01 2021] A windchill sprite tries to smash YOU, but YOU block with your staff!", "A windchill sprite", "YOU", "smash", "YOU block with your staff")]
        [InlineData("[Mon Aug 05 02:05:12 2019] An enchanted Syldon stalker tries to crush YOU, but YOU riposte! (Strikethrough)", "An enchanted Syldon stalker", "YOU", "crush", "YOU riposte")]
        [InlineData("[Fri Mar 04 21:28:19 2022] A failed reclaimer tries to punch YOU, but YOUR magical skin absorbs the blow!", "A failed reclaimer", "YOU", "punch", "YOUR magical skin absorbs the blow")]
        [InlineData("[Tue May 17 19:38:42 2022] Stormfur`s pet tries to crush a frothing shadowmane, but misses! (Flurry)", "Stormfur`s pet", "a frothing shadowmane", "crush", "misses")]
        [InlineData("[Tue Jun 07 19:35:59 2022] A Truefaith coercer tries to hit Morn, but Morn's magical skin absorbs the blow!", "A Truefaith coercer", "Morn", "hit", "Morn's magical skin absorbs the blow")]
        [InlineData("[Sun Jun 26 19:55:25 2022] Direkein tries to slash Zi-Thuuli of the Granite Claw, but misses!", "Direkein", "Zi-Thuuli of the Granite Claw", "slash", "misses")]
        public void Misses(string input, string actingActor, string targetActor, string triedTo, string butWhathappened)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.Miss, pa.ParseMatchType);
            Assert.Equal(actingActor, pa.ActingActor);
            Assert.Equal(targetActor, pa.TargetActor);
            Assert.Equal(triedTo, pa.Action);
            Assert.Equal(butWhathappened, pa.What);
        }

        [Theory]
        [InlineData("[Tue May 17 19:38:42 2022] Stormfur`s pet tries to crush a frothing shadowmane, but misses! (Flurry)", "(Flurry)")]
        [InlineData("[Tue Jun 07 19:48:08 2022] South Deathknell Watcher tries to hit Kenny, but Kenny's magical skin absorbs the blow! (Wild Rampage)", "(Wild Rampage)")]
        [InlineData("[Tue Jun 07 19:48:17 2022] South Deathknell Watcher tries to hit Dannynine`s pet, but misses! (Wild Rampage)", "(Wild Rampage)")]
        public void MissedExtra(string input, string extra)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.Miss, pa.ParseMatchType);
            Assert.Equal(extra, pa.Extra);
        }

        [Theory]
        [InlineData("[Tue Feb 08 21:29:28 2022] A slippery sludge tries to hit Zygorian, but misses!", "A slippery sludge", "hit", "Zygorian", "misses", null)]
        [InlineData("[Tue Feb 08 21:29:28 2022] A slippery sludge hits Zygorian for 220 points of damage.", "A slippery sludge", "hits", "Zygorian", null, 220)]
        [InlineData("[Thu Apr 21 19:34:39 2022] a Deep Orc guard hit Lalor`s pet for 1725 points of magic damage by Orc Frenzy.", "a Deep Orc guard", "hit", "Lalor`s pet", null, 1725)]
        public void PlayersGettingHit(string input, string who, string triedTo, string target, string butWhathappened, int? howMuch)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.NotEqual(ParseMatchTypes.ParseFailed, pa.ParseMatchType);
            Assert.Equal(butWhathappened, pa.What);
            Assert.Equal(who, pa.ActingActor);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(triedTo, pa.Action);
            Assert.Equal(howMuch, pa.Amount);
        }

        [Theory]
        [InlineData("[Tue May 17 20:56:02 2022] Hatchet the Torturer tries to slash Vyskudra, but misses! (Wild Rampage)", null, "(Wild Rampage)")]
        [InlineData("[Tue May 17 20:56:02 2022] Hatchet the Torturer tries to slash Quelthalis, but Quelthalis dodges! (Wild Rampage)", null, "(Wild Rampage)")]
        [InlineData("[Tue May 17 20:56:02 2022] Hatchet the Torturer tries to slash Shinai, but Shinai blocks! (Wild Rampage)", null, "(Wild Rampage)")]
        [InlineData("[Tue May 17 20:56:02 2022] Hatchet the Torturer slashes Vyskudra for 863 points of damage. (Wild Rampage)", 863, "(Wild Rampage)")]
        public void WildRampage(string input, int? amount, string extra)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(extra, pa.Extra);
            Assert.Equal(amount, pa.Amount);
        }

        [Theory]
        [InlineData("[Tue May 24 19:38:33 2022] Simon hit a watchful gargoyle for 2466 points of cold damage by Spark of Ice.", 2466, null)]
        [InlineData("[Tue May 24 19:38:33 2022] Simonb hit a watchful gargoyle for 6103 points of cold damage by Cryomancy III. (Critical)", 6103, "(Critical)")]
        public void Spells(string input, int amount, string extra)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.Hit, pa.ParseMatchType);
            Assert.Equal(extra, pa.Extra);
            Assert.Equal(amount, pa.Amount);
        }

        [Theory]
        [InlineData("[Tue May 24 19:00:23 2022] Simon begins casting Force Shield.")]
        [InlineData("[Tue Jun 07 22:12:25 2022] Spunge begins singing Chorus of Life.")]
        [InlineData("[Tue Jun 07 22:07:01 2022] Wurzl`s ward begins casting Nature's Restoration VIII.")]
        [InlineData("[Tue Jun 07 22:07:01 2022] Shioban begins singing Selo's Accelerating Chorus.")]
        [InlineData("[Tue Jun 07 19:32:05 2022] Yasix begins casting Alter Plane: Theater of Blood.")]
        [InlineData("[Tue Jun 07 19:37:08 2022] You begin casting Stunning Kick III.")]
        // [Thu Jun 02 21:50:25 2022] Zyrtex begins casting Intensity of the Resolute.
        // [Fri Jun 03 20:11:31 2022] Deminisher begins casting Glyph of Ultimate Power II.
        public void BeginCastingSpells(string input)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.BeginCasting, pa.ParseMatchType);
        }

        [Theory]
        [InlineData("[Fri Jun 03 20:11:31 2022] Deminisher is infused with ultimate power.", "Deminisher", "infused with ultimate power")]
        public void AffectedBySpell(string input, string target, string skill)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.AffectedBySpell, pa.ParseMatchType);
            Assert.Equal(target, pa.ActingActor);
            Assert.Equal(skill, pa.Skill);
        }

        [Theory]
        [InlineData("[Tue May 17 21:12:57 2022] You resist a frothing shadowmane's Werewolf Howl!", "a frothing shadowmane", "You", "Werewolf Howl")]
        [InlineData("[Sun May 22 20:12:56 2022] Warden Hanvar resisted your Fiery Strike V!", "your", "Warden Hanvar", "Fiery Strike V")]
        [InlineData("[Thu Jun 16 21:45:55 2022] Gateway to Solusek Tower resisted your Fiery Strike V!", "your", "Gateway to Solusek Tower", "Fiery Strike V")]
        [InlineData("[Thu Jun 16 21:47:31 2022] A sun guardian resisted your Freezing Strike V!", "your", "A sun guardian", "Freezing Strike V")]
        [InlineData("[Thu Jun 16 21:51:04 2022] You resist Blaze's Blazing Tears!", "Blaze", "You", "Blazing Tears")]
        [InlineData("[Fri Jun 17 19:30:59 2022] You resist Math Wintersong's Burst of Fire!", "Math Wintersong", "You", "Burst of Fire")]
        [InlineData("[Fri Jun 17 22:23:29 2022] You resist Pxet Elite Blademaster's Grasp of Muram!", "Pxet Elite Blademaster", "You", "Grasp of Muram")]
        [InlineData("[Tue Jun 21 22:41:26 2022] R`kazzi of the Obsidian Claw resisted your Distorting Reflection!", "your", "R`kazzi of the Obsidian Claw", "Distorting Reflection")]
        [InlineData("[Tue Jun 21 22:53:12 2022] Mayong Mistmoore(Distracted) resisted your Fiery Strike V!", "your", "Mayong Mistmoore(Distracted)", "Fiery Strike V")]
        [InlineData("[Thu Jun 23 21:07:53 2022] Snowtail, Guardian of Razorthorn resisted your Freezing Strike V!", "your", "Snowtail, Guardian of Razorthorn", "Freezing Strike V")]
        [InlineData("[Thu Jun 23 21:15:00 2022] Sullon Zek, Mistress of Rage resisted your Freezing Strike V!", "your", "Sullon Zek, Mistress of Rage", "Freezing Strike V")]
        public void SpellsResisted(string input, string actor, string target, string skill)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.Resisted, pa.ParseMatchType);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(skill, pa.Skill);
        }

        [Theory]
        [InlineData("[Tue May 17 21:23:49 2022] Alexsine's Resist Magic spell is interrupted.")]
        [InlineData("[Tue May 24 19:15:36 2022] Simon's Force Shield spell is interrupted.")]
        [InlineData("[Sat Jun 25 20:26:05 2022] Pinetree's Dawnstrike spell fizzles!")]
        public void Interupted(string input)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.InteruptedOrFizzled, pa.ParseMatchType);
        }

        [Theory]
        [InlineData("[Tue May 17 19:38:55 2022] A watchful gargoyle has been slain by Fybbs!", "Fybbs", "A watchful gargoyle")]
        [InlineData("[Sat Jun 25 16:56:03 2022] You have slain a wyvern hatchling!", "You", "a wyvern hatchling")]
        public void Slain(string input, string actor, string target)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.Slain, pa.ParseMatchType);
            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(target, pa.TargetActor);
        }

        [Theory]
        [InlineData("[Tue Jun 07 19:48:25 2022] Julliette activates Speed Focus Discipline.", "Julliette", "Speed Focus")]
        [InlineData("[Tue Jun 07 19:48:27 2022] You activate Innerflame Discipline.", "You", "Innerflame")]
        [InlineData("[Sat Jun 25 16:45:03 2022] Mycolo activates Crippling Strike.", "Mycolo", "Crippling Strike")]
        [InlineData("[Sat Jun 25 21:19:06 2022] You activate Fists of Wu.", "You", "Fists of Wu")]
        [InlineData("[Sun Jun 26 19:57:27 2022] Benifax activates Destroyer's Volley.", "Benifax", "Destroyer's Volley")]
        public void ActivateDiscs(string input, string actor, string skill)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.ActivateDiscs, pa.ParseMatchType);
            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(skill, pa.Skill);
        }

        [Theory]
        [InlineData("[Tue Sep 06 20:15:47 2022] Bullshot is cured of Tainted Arrow Salvo by Sugpropp.", "Bullshot", "Tainted Arrow Salvo", "Sugpropp")]
        public void CuredBySkill(string input, string target, string skill, string actor)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.Cured, pa.ParseMatchType);
            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(target, pa.TargetActor);
            Assert.Equal(skill, pa.Skill);
        }

        [Theory]
        [InlineData("[Tue Nov 15 18:43:13 2022] You have joined the raid.", "You", "joined")]
        [InlineData("[Tue Nov 15 18:43:24 2022] Fidel joined the raid.", "Fidel", "joined")]
        [InlineData("[Tue Nov 15 19:27:36 2022] Mush has left the raid.", "Mush", "left")]
        [InlineData("[Tue Nov 15 21:19:56 2022] Madlez has left the raid.", "Madlez", "left")]
        [InlineData("[Tue Nov 15 15:14:51 2022] Your raid was disbanded.", "You", "left")]
        public void JoiningAndLeavingRaid(string input, string actor, string action)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.RaidAction, pa.ParseMatchType);
            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(action, pa.Action);
        }

        [Theory]
        [InlineData("[Sat Feb 07 18:18:36 2026] Micel hit a training dummy for 5774 points of non-melee damage.", "Micel", "Proc", 5774)]
        public void ProcDamage(string input, string actor, string action, int amount)
        {
            PlayerAction pa = ActionParser.Parse(input);
            Assert.Equal(ParseMatchTypes.RaidAction, pa.ParseMatchType);
            Assert.Equal(actor, pa.ActingActor);
            Assert.Equal(action, pa.Action);
            Assert.Equal(amount, pa.Amount);
        }

       

        //[Theory]
        //[InlineData("[Tue Sep 06 20:15:47 2022] Bullshot is cleansed of corruption.", "Bullshot", "cleansed of corruption")]
        // ^\[(?'occuredAt'[a - zA - z0 - 9:\s] +)\] (?'target'[a-zA-Z\s'`]+?) is cleansed of (?'skill'.*).$
        //public void Cured(string input, string target, string skill)
        //{
        //    PlayerAction pa = ActionParser.Parse(input);
        //    Assert.Equal(ParseMatchTypes.Cured, pa.ParseMatchType);

        //    Assert.Equal(target, pa.TargetActor);
        //    Assert.Equal(skill, pa.Skill);
        //}

        //private class MockOutput //: IActionConsumer
        //{
        //    public Dictionary<int, PlayerAction> events = new Dictionary<int, PlayerAction>();

        //    public int eventCount = 0;

        //    public Task Consume(IEnumerable<PlayerAction> actions)
        //    {
        //        foreach (var action in actions)
        //        {
        //            events[eventCount++] = action;
        //        }
        //        return null;
        //    }
        //}
    }
}
