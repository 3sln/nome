  if (cssMetricsOutput) {
    const asks = JSON.parse(process.env.NOME_COUNTER_ASKS);
    const all = await call('Accessibility.getFullAXTree');
    const records = new Map(all.nodes.map(n=>[n.nodeId,n]));
    const answer=[];
    function words(node) {
      if(!node)return '';
      const role=node.role?.value;
      if(role==='StaticText'||role==='ListMarker')return node.name?.value||'';
      return (node.childIds||[]).map(id=>words(records.get(id))).join('');
    }
    for(const ask of asks){
      const [id,slot]=ask.split(':');
      const expression='(()=>{const roots=[document];while(roots.length){const root=roots.shift();const found=root.getElementById?.('+JSON.stringify(id)+');if(found)return found;for(const e of root.querySelectorAll("*"))if(e.shadowRoot)roots.push(e.shadowRoot);}return null})()';
      const object=await call('Runtime.evaluate',{expression,returnByValue:false});
      if(!object.result.objectId)throw new Error('Missing element '+id);
      const description=await call('DOM.describeNode',{objectId:object.result.objectId,depth:0,pierce:true});
      let backend=description.node.backendNodeId;
      if(slot!=='self'){
        const pseudo=(description.node.pseudoElements||[]).find(n=>n.pseudoType===slot);
        if(!pseudo){answer.push('');continue;}
        backend=pseudo.backendNodeId;
      }
      const part=await call('Accessibility.getPartialAXTree',{backendNodeId:backend,fetchRelatives:true});
      for(const node of part.nodes)records.set(node.nodeId,node);
      const root=part.nodes.find(n=>n.backendDOMNodeId===backend)||[...records.values()].find(n=>n.backendDOMNodeId===backend);
      if(!root)throw new Error('Missing generated accessibility node '+ask);
      answer.push(words(root));
    }
    writeFileSync(cssMetricsOutput,JSON.stringify(answer,null,2)+'\n');
  }
