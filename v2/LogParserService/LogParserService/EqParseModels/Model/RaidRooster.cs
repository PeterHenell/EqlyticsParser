using System;
using System.Collections.Generic;
using System.IO;

namespace EqParseModels.Models
{
    public class RaidRooster
    {
        public DateTime TakenAt { get; set; }
        //public string RaidRoosterFile { get; set; }
        public Dictionary<string, Player> AttendingMembers { get; set; }

        public RaidRooster()
        {
            AttendingMembers = new Dictionary<string, Player>();
        }

        public bool MemberIsInRooster(string actorName)
        {
            return AttendingMembers.ContainsKey(actorName);
        }

        public void Add(Player player)
        {
            AttendingMembers.Add(player.Name, player);
        }
    }
}