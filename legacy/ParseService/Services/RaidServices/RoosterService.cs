using System;
using System.Collections.Generic;
using System.IO;
using System.Text.RegularExpressions;
using System.Threading.Tasks;
using Model;

namespace ParseService.Services.RaidServices
{
    public class RoosterService
    {
       // private static string pattern = "Outputfile Complete: (.*)";
        private readonly RaidRooster rooster;

        private RoosterService() {}

        private RoosterService(RaidRooster rooster)
        {
            this.rooster = rooster;
        }

        public bool IsPlayer(string actorName)
        {
            return rooster.MemberIsInRooster(actorName);
        }

        public static RoosterService CreateEmpty()
        {
            return new RoosterService(new RaidRooster());
        }

        public static RoosterService FromFile(string roosterFilePath)
        {
            var rooster = new RaidRooster();
            
            //var lines = File.ReadAllLines(roosterFilePath);
            //foreach (var line in lines)
            //{
            //    var player = Player.Parse(line);
            //    rooster.Add(player);
            //    //Console.WriteLine(player.Name);
            //}
            return new RoosterService(rooster);
        }
    }
}