using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class MissParser : LogParserBase
    {
        private readonly static Regex missesRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s`'\-:]+?) (tries to|try to) (?'action'[a-zA-Z]+?) (?'target'[a-zA-Z\-:'` ]+?), but (?'what'[a-zA-Z\s']+?)!(?'extra' \([a-zA-Z\s]+?\))?$"
          , RegexOptions.IgnoreCase | RegexOptions.Compiled
          , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return missesRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = missesRegex.Match(input);
            var pa = Match(match, ParseMatchTypes.Miss);
            if (pa.Action == "frenzy" || pa.Action == "frenzies")
            {
                pa.TargetActor = pa.TargetActor.Replace("on ", "");
            }
            return pa;
        }
    }
}
