using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class BeginCastingParser : LogParserBase
    {
        private readonly static Regex lootRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s`]+?) (begins|begin) (casting|singing) (?'skill'[a-zA-Z\s\:`'\.]+?).$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return lootRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            //var pa = new PlayerAction(ParseMatchTypes.BeginCasting);

            //var match = lootRegex.Match(input);
            //pa.Action = "begin casting";
            //pa.EventOccuredAt = ParseDate(match);
            //pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            //pa.Skill = match.Groups["skill"].Captures[0].Value;
            var match = lootRegex.Match(input);
            var pa = Match(match, ParseMatchTypes.BeginCasting);

            return pa;
        }
    }
}
