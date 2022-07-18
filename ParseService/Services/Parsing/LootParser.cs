using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class LootParser : LogParserBase
    {
        private readonly static Regex lootRegex = new Regex(@"^\[(.+)\] --([a-zA-Z]+?) (have|has) looted (a|\d) ([a-zA-Z' ]+?) from ([a-zA-Z' \-:]+?).--$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return lootRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.Loot);

            var match = lootRegex.Match(input);
            pa.Action = "looted";
            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups[2].Captures[0].Value;
            if (match.Groups[4].Captures[0].Value == "a")
                pa.Amount = 1;
            else
                pa.Amount = int.Parse(match.Groups[4].Captures[0].Value);
            pa.What = match.Groups[5].Captures[0].Value;
            pa.TargetActor = match.Groups[6].Captures[0].Value;
            return pa;
        }
    }
}
