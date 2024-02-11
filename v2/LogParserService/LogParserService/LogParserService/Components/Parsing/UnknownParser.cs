using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class UnknownParser : LogParserBase
    {
        public override bool CanParse(string line)
        {
            return true;
        }

        public override PlayerAction Parse(string line)
        {            
            return PlayerAction.FailedParse(line);
        }
    }
}
