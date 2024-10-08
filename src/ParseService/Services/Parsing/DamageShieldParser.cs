using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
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
            if (damageShieldDamage.IsMatch(input))
            {
                var match = damageShieldDamage.Match(input);
                var pa = Match(match, ParseMatchTypes.DamageShield);
                
                pa.Type = "non-melee damage";
                pa.Action = "Damage Shield";
                
                return pa;
            }
            else
            {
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
