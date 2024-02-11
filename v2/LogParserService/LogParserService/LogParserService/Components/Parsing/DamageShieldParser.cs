using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class DamageShieldParser : LogParserBase
    {
        private static readonly Regex
            damageShieldDamage =
                new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s]+?) is (?'type'[a-zA-Z]+?) by (?'actor'[a-zA-Z]+?)('s|) (?'skill'[a-zA-Z\.]+?) for (?'amount'[\d]+) points of non-melee damage.$",
                    RegexOptions.IgnoreCase | RegexOptions.Compiled,
                    TimeSpan.FromMilliseconds(200));

        private static readonly Regex
            damageShieldDamageNoActor =
                new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s]+?) was (?'skill'[a-zA-Z\s]+?) for (?'amount'[\d]+) points of non-melee damage.$",
                    RegexOptions.IgnoreCase | RegexOptions.Compiled,
                    TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return damageShieldDamage.IsMatch(input) ||
            damageShieldDamageNoActor.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            //var pa = new PlayerAction(ParseMatchTypes.DamageShield);
            if (damageShieldDamage.IsMatch(input))
            {
                var match = damageShieldDamage.Match(input);
                var pa = Match(match, ParseMatchTypes.DamageShield);

                //var match = damageShieldDamage.Match(input);

                //pa.EventOccuredAt = ParseDate(match);
                //pa.ActingActor = match.Groups["actor"].Captures[0].Value;
                //pa.TargetActor = match.Groups["target"].Captures[0].Value;
                pa.Type = "non-melee damage";
                pa.Action = "Damage Shield";
                //pa.Skill = match.Groups["skill"].Captures[0].Value;
                //int amount;
                //if (
                //    int
                //        .TryParse(match.Groups["amount"].Captures[0].Value,
                //        out amount)
                //) pa.Amount = amount;
                return pa;
            }
            else
            {
                //    var match = damageShieldDamageNoActor.Match(input);
                //    pa.EventOccuredAt = ParseDate(match);
                //    pa.TargetActor = match.Groups["target"].Captures[0].Value;
                //    pa.Skill = match.Groups["skill"].Captures[0].Value;
                //    int amount;
                //    if (
                //        int
                //            .TryParse(match.Groups["amount"].Captures[0].Value,
                //            out amount)
                //    ) pa.Amount = amount;

                var match = damageShieldDamageNoActor.Match(input);
                var pa = Match(match, ParseMatchTypes.DamageShield);
                pa.ActingActor = "unknown";
                pa.Type = "non-melee damage";
                pa.Action = "Damage Shield";
                return pa;
            }


        }
    }
}
