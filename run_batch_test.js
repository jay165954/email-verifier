const fs = require('fs');

async function testList() {
  const content = fs.readFileSync('test_user_list.txt', 'utf-8');
  const emails = content.split(/\r?\n/).map(e => e.trim()).filter(Boolean);

  console.log(`Testing ${emails.length} emails against JayVerify Pro...`);
  
  const results = [];
  const counts = { VALID: 0, RISKY: 0, INVALID: 0 };
  
  for (let i = 0; i < emails.length; i++) {
    const email = emails[i];
    try {
      const res = await fetch(`http://15.252.236.194/api/verify-quick?email=${encodeURIComponent(email)}`);
      const data = await res.json();
      results.push(data);
      counts[data.status] = (counts[data.status] || 0) + 1;
      console.log(`[${i+1}/${emails.length}] ${email} -> ${data.status} (${data.score}%) : ${data.reason}`);
    } catch(err) {
      console.error(`Error on ${email}:`, err.message);
    }
  }

  console.log("\n=================== FINAL SUMMARY ===================");
  console.log(`Total Emails Tested: ${results.length}`);
  console.log(`VALID:   ${counts.VALID} (${((counts.VALID / results.length) * 100).toFixed(1)}%)`);
  console.log(`RISKY:   ${counts.RISKY} (${((counts.RISKY / results.length) * 100).toFixed(1)}%)`);
  console.log(`INVALID: ${counts.INVALID} (${((counts.INVALID / results.length) * 100).toFixed(1)}%)`);
  console.log("=====================================================");

  fs.writeFileSync('batch_verification_results.json', JSON.stringify({ counts, results }, null, 2));
}

testList();
