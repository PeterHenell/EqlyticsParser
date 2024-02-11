using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class LootParser : LogParserBase
    {
        private readonly static Regex lootRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] --(?'actor'[a-zA-Z]+?) (have|has) looted (?'amount'a|\d) (?'what'[a-zA-Z' ]+?) from (?'target'[a-zA-Z' \-:]+?).--$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return lootRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = lootRegex.Match(input);
            var pa = Match(match, ParseMatchTypes.Loot);

            pa.Action = "looted";
            if (match.Groups["amount"].Captures[0].Value == "a")
                pa.Amount = 1;
            else
                pa.Amount = int.Parse(match.Groups[4].Captures[0].Value);
            return pa;
        }
    }
}
