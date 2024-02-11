
using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class SlainParser : LogParserBase
    {
        private readonly static Regex slainRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'target'[a-zA-Z\s'`:]+?) has been slain by (?'actor'[a-zA-Z'`:\s]+?)!$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        
        private readonly static Regex youHaveSlainRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'You) have slain (?'target'[a-zA-Z\s'`:]+?)!$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        
        public override bool CanParse(string input)
        {
            return slainRegex.IsMatch(input) || youHaveSlainRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.Slain);

            Match match = slainRegex.IsMatch(input) ? slainRegex.Match(input) : youHaveSlainRegex.Match(input);
            
            pa.Action = "slain";
            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.TargetActor = match.Groups["target"].Captures[0].Value;
           

            return pa;
        }
    }
}
