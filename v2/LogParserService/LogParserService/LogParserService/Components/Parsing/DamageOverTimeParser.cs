using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class DamageOverTimeParser : LogParserBase
    {
        private readonly static Regex damageOverTimeRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s'`\-:]+?) (has|have) taken (?'amount'\d+) damage (from|by) (?'skill'[a-zA-Z\:\s'\.]*?).(?'extra'\s\([a-zA-Z]+?\))?$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        private readonly static Regex otherPlayerDamageOverTime = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s'\-:]+?) (has|have) taken (?'amount'\d+) damage from (?'skill'[a-zA-Z\:\s'\.]*?) by (?'actor'[a-zA-Z\s'\-:]*)\.(?'extra'\s\([a-zA-Z]+?\))?$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        private readonly static Regex yourDamageOverTime = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s'\-:]+?) (has|have) taken (?'amount'\d+) damage from your (?'skill'[a-zA-Z\:\s'\.]*?)\.(?'extra'\s\([a-zA-Z]+?\))?$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));


        public override bool CanParse(string input)
        {
            return otherPlayerDamageOverTime.IsMatch(input) || yourDamageOverTime.IsMatch(input) || damageOverTimeRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            if (otherPlayerDamageOverTime.IsMatch(input))
            {
                var match = otherPlayerDamageOverTime.Match(input);
                var pa = Match(match, ParseMatchTypes.DamageOverTime);
                pa.Action = "Damage Over Time";

                return pa;
            }
            else if (yourDamageOverTime.IsMatch(input))
            {
                var match = yourDamageOverTime.Match(input);
                var pa = Match(match, ParseMatchTypes.DamageOverTime);
                pa.Action = "Damage Over Time";
                pa.ActingActor = "YOU";

                return pa;
            }
            else
            {
                var match = damageOverTimeRegex.Match(input);
                var pa = Match(match, ParseMatchTypes.DamageOverTime);
                pa.Action = "Damage Over Time";

                return pa;
            }
        }
    }
}

